package logic

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"uuid"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/chart"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// videoExtensions are the background video formats games play. A background.* file is only a video with
// one of these; background.png or .jpg is a still image and stays.
var videoExtensions = []string{".avi", ".m4v", ".mkv", ".mov", ".mp4", ".mpeg", ".mpg", ".ogv", ".vp8", ".webm", ".wmv"}

// ExecuteCleanup archives the songs a scan flags in the given libraries, then tidies them; with none
// given, every local and server library (see ScanLibrary). A full cleanup skips a server it can't reach,
// as a full scan does. A non-nil cleanup replaces this instance's cleanup rules for the run.
func (s *Service) ExecuteCleanup(ctx context.Context, libraryIDs []string, cleanup *model.CleanupSettings) error {
	targets, err := s.cleanupTargets(ctx, libraryIDs)
	if err != nil {
		return err
	}

	// As in ScanLibrary, servers are cleaned up at once and alongside the local cleanup.
	serverErrs := make([]error, len(targets.servers))

	var localErr error

	var wg sync.WaitGroup

	for i, library := range targets.servers {
		wg.Go(func() {
			b, err := s.backendOf(library)
			if err != nil {
				serverErrs[i] = err

				return
			}

			serverErrs[i] = b.cleanup(ctx, cleanup)
		})
	}

	if len(targets.local) > 0 {
		localErr = s.cleanupLocal(ctx, s.settings.Load().WithCleanup(cleanup), targets.libraries, targets.local)
	}

	wg.Wait()

	errs := []error{localErr}

	for i, library := range targets.servers {
		switch err := serverErrs[i]; {
		case err == nil:
		case len(libraryIDs) == 0:
			s.logger.Warn().Err(err).Str("libraryID", library.ID).Msg("Couldn't clean up server library")
		default:
			errs = append(errs, fmt.Errorf("%s: %w", library.Name, err))
		}
	}

	return errors.Join(errs...)
}

// IdentifySongsToArchive returns the songs cleanup would archive among a scan's results: every duplicate
// but the best copy, and every invalid song, sparing allowlisted ones. A server library's songs count as
// archivable, as its scan's results are archived on its server.
func (s *Service) IdentifySongsToArchive(ctx context.Context, songs []*model.Song, invalidSongs []*model.Song) ([]*model.Song, error) {
	libraries, err := s.FindLibraries(ctx)
	if err != nil {
		return nil, err
	}

	return identifyByScanGroup(s.settings.Load(), songs, invalidSongs, mapLibraries(libraries)), nil
}

// archiveSong moves a library song (scan result, library-relative) under the archive root and flags
// it archived, reporting false when it left an allowlisted song alone. The folder name carries the song ID so archived copies of the same song can't collide.
func (s *Service) archiveSong(ctx context.Context, library *model.Library, song *model.Song) (bool, error) {
	if filepath.Clean(song.Directory) == "." {
		return false, errSongAtLibraryRoot
	}

	if song.ID == "" {
		song.ID = uuid.NewV7().String()
	}

	// The scan's copy of the allowlist flag is stale when the song was allowlisted during a long cleanup.
	if current, err := s.FindSongByID(ctx, song.ID); err == nil && current.Allowlisted {
		return false, nil
	} else if err != nil && !errors.Is(err, model.ErrNoResult) {
		return false, err
	}

	archiveDir, err := getArchivePath(library)
	if err != nil {
		return false, err
	}

	s.logger.Debug().Str("from", song.Directory).Str("archive", archiveDir).Msg("Archiving song")

	err = s.moveSong(library, song, filepath.Join(archiveDir, fmt.Sprintf("%s (%s)", song.Directory, song.ID)), true)
	if err != nil {
		return false, fmt.Errorf("move to archive: %w", err)
	}

	// Only the folder and archived flag change on the row, which is re-read so nothing changed meanwhile
	// is reverted (an allowlist); rewriting song.ini here would reformat the user's file. A song not yet
	// indexed has no row, and the reindex after cleanup records it from its new location. The folder has
	// already moved, so the write outlives a cancelled ctx.
	ctx = context.WithoutCancel(ctx)

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		fresh, err := tx.FindSongByID(ctx, song.ID)
		if err != nil && !errors.Is(err, model.ErrNoResult) {
			return fmt.Errorf("find song: %w", err)
		}

		if err == nil {
			fresh.Directory, fresh.Archived = song.Directory, song.Archived

			if err = tx.UpdateSong(ctx, fresh); err != nil {
				return fmt.Errorf("update song: %w", err)
			}
		}

		if !strings.HasPrefix(song.MoveReason, invalidDifficultyReason) || untitled(song) {
			return nil
		}

		return tx.CreateBlocklistEntry(ctx, newBlocklistEntry(song))
	}); err != nil {
		return false, fmt.Errorf("record archived song: %w", err)
	}

	return true, nil
}

// bestSong returns the index of the copy in group to keep.
func bestSong(settings *model.Settings, group []*model.Song, libMap map[string]*model.Library, archivable func(*model.Library) bool) int {
	best := 0

	for i := 1; i < len(group); i++ {
		if isBetter(settings, group[i], archivable(libMap[group[i].LibraryID]), group[best], archivable(libMap[group[best].LibraryID])) {
			best = i
		}
	}

	return best
}

// cleanedLocally reports whether a local cleanup archives a library's songs: only a local library's. A
// synced remote or server folder is only compared against.
func cleanedLocally(lib *model.Library) bool {
	return lib == nil || lib.Type == model.LibraryLocal
}

// cleanupLocal archives what a scan of the toScan folders flags, then tidies the local ones among them,
// even when nothing in one needed archiving, so a cleanup still deletes videos and empty folders. It
// stops archiving once ctx is done, and reports how many songs it failed to archive.
func (s *Service) cleanupLocal(ctx context.Context, settings *model.Settings, libraries []*model.Library, toScan []*model.Library) error {
	results := s.scanLibraries(ctx, settings, libraries, toScan)
	libMap := mapLibraries(libraries)

	var failed int

	var firstErr error

	for _, song := range results.SongsToArchive {
		if ctx.Err() != nil {
			break
		}

		if _, err := s.archiveSong(ctx, libMap[song.LibraryID], song); err != nil {
			s.logger.Error().Err(err).Str("songID", song.ID).Str("directory", song.Directory).Msg("Failed to archive song")

			failed++

			if firstErr == nil {
				firstErr = err
			}
		}
	}

	// A cancelled cleanup stops here, rather than tidying every library.
	if ctx.Err() != nil {
		return ctx.Err() //nolint:wrapcheck // A stopped cleanup reports the cancellation as is.
	}

	for _, library := range toScan {
		if cleanedLocally(library) {
			s.tidyLibrary(ctx, settings, library)
		}
	}

	if failed > 0 {
		return fmt.Errorf("%d songs not archived: %w", failed, firstErr)
	}

	return ctx.Err() //nolint:wrapcheck // A stopped cleanup reports the cancellation as is.
}

// difficultyCount counts the difficulties a song charts by hand; Instruments also lists the generated ones.
func difficultyCount(song *model.Song) int {
	count := 0
	for _, diffs := range song.Instruments {
		count += len(diffs)
	}

	return count - len(song.Generated)
}

// handCharted reports whether a has none of its difficulties generated but charts by hand every one
// generated for b.
func handCharted(a *model.Song, b *model.Song) bool {
	if len(a.Generated) > 0 || len(b.Generated) == 0 {
		return false
	}

	for _, section := range b.Generated {
		if diff, inst, ok := chart.SectionParts(section); !ok || !model.HasDifficulty(a.Instruments[inst], diff) {
			return false
		}
	}

	return true
}

// identifyByScanGroup identifies songs to archive grouped as ScanLibrary judged them: the local libraries
// together, and each server library alone on its server. The synced folders a local scan compared
// against aren't in its results, so duplicates of those can't be found again here.
func identifyByScanGroup(settings *model.Settings, songs []*model.Song, invalidSongs []*model.Song, libMap map[string]*model.Library) []*model.Song {
	group := func(song *model.Song) string {
		if lib := libMap[song.LibraryID]; lib != nil && lib.Type == model.LibraryServer {
			return lib.ID
		}

		return ""
	}

	groups := make(map[string]bool)
	valid := make(map[string][]*model.Song)
	invalid := make(map[string][]*model.Song)

	for _, song := range songs {
		key := group(song)
		groups[key], valid[key] = true, append(valid[key], song)
	}

	for _, song := range invalidSongs {
		key := group(song)
		groups[key], invalid[key] = true, append(invalid[key], song)
	}

	notRemote := func(lib *model.Library) bool { return lib == nil || lib.Type != model.LibraryRemote }
	toArchive := make([]*model.Song, 0)

	for key := range groups {
		toArchive = append(toArchive, identifySongsToArchive(settings, valid[key], invalid[key], libMap, notRemote)...)
	}

	return toArchive
}

// identifySongsToArchive returns every duplicate but the best copy and every invalid song, among
// libraries archivable accepts; allowlisted songs are spared.
func identifySongsToArchive(settings *model.Settings, songs []*model.Song, invalidSongs []*model.Song, libMap map[string]*model.Library, archivable func(*model.Library) bool) []*model.Song {
	songGroups := make(map[string][]*model.Song)

	for _, song := range songs {
		if untitled(song) {
			continue
		}

		key := model.SongKey(song.Artist, song.Name, "")
		songGroups[key] = append(songGroups[key], song)
	}

	toArchive := make([]*model.Song, 0)

	for _, group := range songGroups {
		if len(group) <= 1 {
			continue
		}

		// Map order is random; a fixed order makes ties pick the same copy every run.
		slices.SortFunc(group, func(a *model.Song, b *model.Song) int {
			return cmp.Or(cmp.Compare(a.LibraryID, b.LibraryID), cmp.Compare(a.Directory, b.Directory))
		})

		bestIdx := bestSong(settings, group, libMap, archivable)

		for i, song := range group {
			if i == bestIdx || song.Allowlisted || !archivable(libMap[song.LibraryID]) {
				continue
			}

			song.MoveReason = "Duplicate"
			song.Duplicate = true

			if len(libMap) > 1 {
				bestLibName := "another"
				if bestLib, ok := libMap[group[bestIdx].LibraryID]; ok {
					bestLibName = bestLib.Name
				}

				song.MoveReason = fmt.Sprintf("Duplicate of song in %s library", bestLibName)
			}

			toArchive = append(toArchive, song)
		}
	}

	for _, song := range invalidSongs {
		if !song.Allowlisted && archivable(libMap[song.LibraryID]) {
			toArchive = append(toArchive, song)
		}
	}

	return toArchive
}

// isBetter reports whether candidate is a better copy to keep than current: one that can't be archived,
// then one meeting the requirements, hand-charted over generated, higher ranked, charting more difficulties by
// hand, and not a WaveGroup release.
func isBetter(settings *model.Settings, candidate *model.Song, candidateArchivable bool, current *model.Song, currentArchivable bool) bool {
	// Prefer the copy that can't be archived, as it stays either way.
	if candidateArchivable != currentArchivable {
		return !candidateArchivable
	}

	candidateMeets, _ := meetsRequirements(candidate, settings.MinRequirements)
	currentMeets, _ := meetsRequirements(current, settings.MinRequirements)
	if candidateMeets != currentMeets {
		return candidateMeets
	}

	// Hand-charted difficulties beat generated ones.
	if handCharted(candidate, current) {
		return true
	}

	if handCharted(current, candidate) {
		return false
	}

	candidateScore := scoreSong(settings, candidate)
	currentScore := scoreSong(settings, current)
	if candidateScore != currentScore {
		return candidateScore > currentScore
	}

	// Unranked copies, such as two custom charts, are judged by how much they chart.
	if candidateCharted, currentCharted := difficultyCount(candidate), difficultyCount(current); candidateCharted != currentCharted {
		return candidateCharted > currentCharted
	}

	// WaveGroup releases lose ties.
	return !strings.Contains(candidate.Artist, "(WaveGroup)") && strings.Contains(current.Artist, "(WaveGroup)")
}

// isVideoFile reports whether a lowercased file name is a background video: video.*, or background.*
// with a video extension.
func isVideoFile(name string) bool {
	return strings.HasPrefix(name, "video.") || strings.HasPrefix(name, "background.") && slices.Contains(videoExtensions, filepath.Ext(name))
}

// mapLibraries keys libraries by ID.
func mapLibraries(libraries []*model.Library) map[string]*model.Library {
	libMap := make(map[string]*model.Library, len(libraries))
	for _, lib := range libraries {
		libMap[lib.ID] = lib
	}

	return libMap
}

// scoreSong ranks a song by its icon and charter from the ranking settings.
func scoreSong(settings *model.Settings, song *model.Song) int {
	return settings.IconRankings[strings.ToLower(song.Icon)] + charterRank(settings, song.Charter)
}

// tidyLibrary runs the post-archive steps: tidying song files per the settings, empty-folder removal, a
// reindex and optional organizing. Failures are logged so one library can't block the rest.
func (s *Service) tidyLibrary(ctx context.Context, settings *model.Settings, lib *model.Library) {
	archivePath, err := getArchivePath(lib)
	if err != nil {
		s.logger.Error().Err(err).Str("libraryID", lib.ID).Msg("Failed to find the library's archive")

		return
	}

	absArchivePath, _ := absClean(archivePath)
	s.tidySongFiles(lib.Path, absArchivePath, settings)

	if err := s.removeEmptyDirs(lib.Path); err != nil {
		s.logger.Error().Err(err).Str("path", lib.Path).Msg("Failed to cleanup empty directories")
	}

	if err := s.indexFolder(ctx, lib.ID); err != nil {
		s.logger.Error().Err(err).Str("libraryID", lib.ID).Msg("Failed to re-index library")
	}

	if settings.OrganizeAutomatically {
		if err := s.organizeLibrary(ctx, lib.ID, settings.FolderOrganizationPattern); err != nil {
			s.logger.Error().Err(err).Str("libraryID", lib.ID).Msg("Failed to automatically organize library after cleanup")
		}
	}
}

// tidySongFiles removes every desktop.ini under root and, per the settings, every background video and
// crowd.* file, and shrinks oversized album art. It skips the skipDir subtree (a library's archive). An
// unreadable folder is skipped rather than ending the walk, so one bad folder can't leave the rest.
func (s *Service) tidySongFiles(root string, skipDir string, settings *model.Settings) {
	// A symlinked root walks as a single file, so the walk starts at its target.
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		s.logger.Warn().Err(err).Str("path", root).Msg("Failed to resolve library path while deleting extra files")

		return
	}

	if resolved, err := filepath.EvalSymlinks(skipDir); err == nil {
		skipDir = resolved
	}

	_ = filepath.WalkDir(realRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			s.logger.Warn().Err(err).Str("path", path).Msg("Skipping unreadable path while deleting extra files")

			return nil
		}

		if d.IsDir() {
			if absPath, _ := absClean(path); absPath == skipDir {
				return filepath.SkipDir
			}

			return nil
		}

		name := strings.ToLower(d.Name())

		if settings.ShrinkAlbumArt && slices.Contains(albumArtNames, name) {
			if _, err = shrinkAlbumArt(path, maxAlbumArtSide); err != nil {
				s.logger.Warn().Err(err).Str("path", path).Msg("Failed to shrink album art")
			}

			return nil
		}

		if name == "desktop.ini" || (settings.DeleteVideoFiles && isVideoFile(name)) || (settings.DeleteCrowdFiles && strings.HasPrefix(name, "crowd.")) {
			if err = os.Remove(path); err != nil { //nolint:gosec // A library or our staging copy; deleting a swapped-in symlink only unlinks it.
				s.logger.Warn().Err(err).Str("path", path).Msg("Failed to delete file")
			}
		}

		return nil
	})
}

// untitled reports whether a song's name normalizes to nothing ("?" and "!!!" both do), so its key
// would match every other such song by the same artist.
func untitled(song *model.Song) bool {
	return model.NormalizeMetadata(song.Name) == ""
}
