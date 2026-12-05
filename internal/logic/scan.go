package logic

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/robtme/chart-media-manager/pkg/audio"
	"github.com/robtme/chart-media-manager/pkg/chart"
	"github.com/robtme/chart-media-manager/pkg/midi"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// Difficulty names as charts spell them.
const (
	difficultyEasy   = "Easy"
	difficultyMedium = "Medium"
	difficultyHard   = "Hard"
	difficultyExpert = "Expert"
)

// invalidDifficultyReason prefixes the reason a chart is archived for broken difficulties (identical
// notes among them). Only these are blocklisted: they're faults in the chart, not the user's settings.
const invalidDifficultyReason = "Invalid difficulty: "

// maxIdenticalDifficulties is how many of an instrument's difficulties may share notes: official charts
// often reuse one for the next, but more means the chart was copied across difficulties.
const maxIdenticalDifficulties = 2

// cleanupScope is what a scan or cleanup covers: every library (for rankings), the folders cleaned or
// compared here together, and the libraries their backend cleans instead: those on a server.
type cleanupScope struct {
	libraries []*model.Library
	local     []*model.Library
	servers   []*model.Library
}

// foundINI is a song.ini a walk found, with the root it was found under and whether that root is the archive.
type foundINI struct {
	archived bool
	path     string
	root     string
}

// parsedSong is a parsed song.ini with the absolute folder it came from, or no song when it was skipped.
type parsedSong struct {
	absDir string
	song   *model.Song
}

// ScanLibrary lists what cleanup would archive in the given libraries, or all of them. Local libraries are
// scanned together so duplicates span them; an unreachable server is named in Unavailable rather than
// failing the scan. A non-nil cleanup replaces this instance's rules.
func (s *Service) ScanLibrary(ctx context.Context, libraryIDs []string, cleanup *model.CleanupSettings) (*model.ScanResults, error) {
	targets, err := s.cleanupTargets(ctx, libraryIDs)
	if err != nil {
		return nil, err
	}

	// Servers are scanned at once and alongside the local scan, so an unreachable one costs one timeout.
	serverResults := make([]*model.ScanResults, len(targets.servers))
	serverErrs := make([]error, len(targets.servers))

	var wg sync.WaitGroup

	for i, library := range targets.servers {
		wg.Go(func() {
			b, err := s.backendOf(library)
			if err != nil {
				serverErrs[i] = err

				return
			}

			serverResults[i], serverErrs[i] = b.scan(ctx, cleanup)
		})
	}

	results := s.scanLibraries(ctx, s.settings.Load().WithCleanup(cleanup), targets.libraries, targets.local)

	wg.Wait()

	for i, library := range targets.servers {
		if err := serverErrs[i]; err != nil {
			if len(libraryIDs) > 0 {
				return nil, fmt.Errorf("%s: %w", library.Name, err)
			}

			s.logger.Warn().Err(err).Str("libraryID", library.ID).Msg("Couldn't scan server library")
			results.Unavailable = append(results.Unavailable, library.Name)

			continue
		}

		results.Merge(serverResults[i])
	}

	return results, nil
}

// chartedDifficulties lists each instrument's charted difficulties, easiest first.
func chartedDifficulties(sequences map[string]map[string]string) map[string][]string {
	charted := make(map[string][]string, len(sequences))

	for instrument, difficulties := range sequences {
		for _, difficulty := range chart.Difficulties {
			if _, ok := difficulties[difficulty]; ok {
				charted[instrument] = append(charted[instrument], difficulty)
			}
		}
	}

	return charted
}

// chartHash fingerprints a notes file, or returns "" when it can't be read.
func chartHash(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

// cleanupTargets resolves the libraries a scan or cleanup covers. With none given it's every local and
// server library, plus the synced remote and server folders a local cleanup compares against (Clone Hero
// loads them too); otherwise just the given ones, of which a remote library can't be cleaned.
func (s *Service) cleanupTargets(ctx context.Context, libraryIDs []string) (cleanupScope, error) {
	libraries, err := s.FindLibraries(ctx)
	if err != nil {
		return cleanupScope{}, err
	}

	scope := cleanupScope{libraries: libraries}

	if len(libraryIDs) == 0 {
		for _, library := range libraries {
			if library.Capabilities.Cleanup && !cleanedLocally(library) {
				scope.servers = append(scope.servers, library)
			}

			if library.Path != "" {
				scope.local = append(scope.local, library)
			}
		}

		return scope, nil
	}

	libMap := mapLibraries(libraries)

	// A library given twice would be scanned twice, and every song archived as a duplicate of itself.
	for _, id := range slices.Compact(slices.Sorted(slices.Values(libraryIDs))) {
		switch library := libMap[id]; {
		case library == nil:
			return cleanupScope{}, fmt.Errorf("find library %s: %w", id, model.ErrNoResult)
		case !library.Capabilities.Cleanup:
			return cleanupScope{}, fmt.Errorf("%s: %w", library.Name, model.ErrLibraryUnsupported)
		case cleanedLocally(library):
			scope.local = append(scope.local, library)
		default:
			scope.servers = append(scope.servers, library)
		}
	}

	return scope, nil
}

// collectScanFiles walks root for song.ini files. skipDir is an archive root inside the
// library; it is only scanned as the archive. An unreadable path below root is logged and skipped, and a
// folder among them is returned too so its songs aren't mistaken for deleted ones; an unreadable root
// fails the walk.
func (s *Service) collectScanFiles(root string, skipDir string, archived bool) ([]foundINI, []string, error) {
	var unreadable []string
	var iniFiles []foundINI

	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}

			s.logger.Warn().Err(err).Str("path", path).Msg("Skipping unreadable path while scanning")

			if d != nil && d.IsDir() {
				unreadable = append(unreadable, path)

				return filepath.SkipDir
			}

			return nil
		}

		if d.IsDir() {
			if path == skipDir || path != root && strings.HasPrefix(d.Name(), tempDirPrefix) {
				return filepath.SkipDir
			}

			return nil
		}

		if strings.ToLower(d.Name()) == songINI {
			iniFiles = append(iniFiles, foundINI{path: path, root: root, archived: archived})
		}

		return nil
	}); err != nil {
		return nil, nil, fmt.Errorf("walk %s: %w", root, err)
	}

	return iniFiles, unreadable, nil
}

// findIdenticalNotes returns, per instrument, the difficulties in any group of more than
// maxIdenticalDifficulties that share identical notes.
func findIdenticalNotes(sequences map[string]map[string]string) map[string][]string {
	identical := make(map[string][]string)

	for instrument, difficulties := range sequences {
		groups := make(map[string][]string)
		for difficulty, notes := range difficulties {
			groups[notes] = append(groups[notes], difficulty)
		}

		for _, group := range groups {
			if len(group) > maxIdenticalDifficulties {
				identical[instrument] = append(identical[instrument], group...)
			}
		}
	}

	return identical
}

// identicalNotesReason describes which instruments had difficulties copied from one another.
func identicalNotesReason(identical map[string][]string) string {
	reasons := make([]string, 0, len(identical))

	for instrument, difficulties := range identical {
		difficulties = slices.Clone(difficulties)
		slices.SortFunc(difficulties, func(a string, b string) int {
			return cmp.Compare(slices.Index(chart.Difficulties, a), slices.Index(chart.Difficulties, b))
		})
		reasons = append(reasons, fmt.Sprintf("%s (%s)", prettyInstrumentName(instrument), strings.Join(difficulties, ", ")))
	}

	slices.Sort(reasons)

	return "identical notes across difficulties for: " + strings.Join(reasons, ", ")
}

// invalidReason reports why a scanned song should be archived, or "" when it's valid. Faults in the chart
// come first, so whether one is blocklisted never depends on the user's requirements.
func invalidReason(settings *model.Settings, song *model.Song) string {
	if (song.HasNotesChart || song.HasNotesMid) && !song.HasValidDifficulty {
		return invalidDifficultyReason + "no supported instruments or difficulties found"
	}

	if identical := judgedIdenticalNotes(settings, song.IdenticalNotes); len(identical) > 0 {
		return invalidDifficultyReason + identicalNotesReason(identical)
	}

	if met, reason := meetsRequirements(song, settings.MinRequirements); !met {
		return "Failed requirements: " + reason
	}

	if met, reason := meetsBitrateRequirement(settings, song); !met {
		return reason
	}

	return ""
}

// judgedIdenticalNotes returns the identical-notes findings that count against a chart: those for
// instruments outside the identicalNotesIgnored setting.
func judgedIdenticalNotes(settings *model.Settings, identical map[string][]string) map[string][]string {
	judged := maps.Clone(identical)
	maps.DeleteFunc(judged, func(instrument string, _ []string) bool {
		return slices.ContainsFunc(settings.IdenticalNotesIgnored, func(ignored string) bool { return model.SameInstrument(instrument, ignored) })
	})

	return judged
}

// keepUnreadable returns the stored songs (keyed by walk folder) in folders that couldn't be read, so they
// keep their row, flags included, until they can be scanned again.
func keepUnreadable(library *model.Library, dbSongsByDir map[string]*model.Song, unreadable []string) ([]*model.Song, error) {
	var kept []*model.Song

	for dir, dbSong := range dbSongsByDir {
		if !slices.ContainsFunc(unreadable, func(bad string) bool { return isWithin(bad, dir) }) {
			continue
		}

		song := *dbSong

		rel, err := songRelDir(library, &song)
		if err != nil {
			return nil, err
		}

		song.Directory = rel
		kept = append(kept, &song)
	}

	return kept, nil
}

// mapSongsByWalkDir keys songs by their folder as the walk sees it: stored folders keep an unresolved
// symlinked root, so each (stored, resolved) root pair translates the prefix.
func mapSongsByWalkDir(dbSongs []*model.Song, roots [][2]string) map[string]*model.Song {
	byDir := make(map[string]*model.Song, len(dbSongs))

	for _, dbSong := range dbSongs {
		dir := filepath.Clean(dbSong.Directory)

		for _, root := range roots {
			if isWithin(root[0], dir) {
				rel, _ := filepath.Rel(root[0], dir)
				dir = filepath.Join(root[1], rel)

				break
			}
		}

		byDir[dir] = dbSong
	}

	return byDir
}

// meetsBitrateRequirement reports whether a song's audio bitrate satisfies the configured per-codec
// minimum. The gate is opt-in: it passes when the bitrate is unknown or no threshold is configured for
// the song's codec.
func meetsBitrateRequirement(settings *model.Settings, song *model.Song) (bool, string) {
	minBitrate := settings.MinBitrates[song.AudioCodec]
	if song.AudioBitrate == 0 || minBitrate <= 0 || song.AudioBitrate >= minBitrate {
		return true, ""
	}

	return false, fmt.Sprintf("Low quality: %dkbps %s (below %dkbps)", song.AudioBitrate, prettyCodec(song.AudioCodec), minBitrate)
}

// parseScanned parses one found song.ini, making its directory relative to the root it was found
// under; a skipped song comes back with only its folder. Already-indexed songs (known, keyed by absolute
// directory) keep their ID and allowlist flag.
func (s *Service) parseScanned(file foundINI, libraryID string, known map[string]*model.Song) parsedSong {
	song := s.processINIFile(file.path)
	if song == nil {
		return parsedSong{absDir: filepath.Dir(file.path)}
	}

	absDir := song.Directory

	relDir, err := filepath.Rel(file.root, absDir)
	if err != nil {
		return parsedSong{}
	}

	song.Directory = relDir
	song.LibraryID = libraryID
	song.Archived = file.archived

	if dbSong, ok := known[absDir]; ok {
		song.ID = dbSong.ID
		song.Allowlisted = dbSong.Allowlisted
		song.AddedAt = dbSong.AddedAt
	}

	// A song with no recorded date is dated by its folder's mtime.
	if song.AddedAt.IsZero() {
		if info, err := os.Stat(absDir); err == nil {
			song.AddedAt = info.ModTime()
		}
	}

	return parsedSong{song: song, absDir: absDir}
}

// prettyCodec returns a human-friendly name for an audio codec.
func prettyCodec(codec string) string {
	switch codec {
	case "vorbis":
		return "OGG Vorbis"
	case "opus":
		return "Opus"
	case "mp3":
		return "MP3"
	case "wav":
		return "WAV"
	default:
		return codec
	}
}

// probeSongBitrate returns the codec and kbps of the directory's highest-bitrate stem, or ("", 0),
// which disables the quality gate for the song.
func (s *Service) probeSongBitrate(dir string) (string, int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", 0
	}

	bestCodec := ""
	bestBitrate := 0

	for _, entry := range entries {
		if entry.IsDir() || !audio.IsAudioFile(entry.Name()) {
			continue
		}

		info, err := audio.Probe(filepath.Join(dir, entry.Name()))
		if err != nil {
			s.logger.Debug().Err(err).Str("file", entry.Name()).Msg("Could not probe audio file")

			continue
		}

		if info.BitrateKBPS > bestBitrate {
			bestBitrate = info.BitrateKBPS
			bestCodec = info.Codec
		}
	}

	return bestCodec, bestBitrate
}

// processINIFile parses a song.ini and the chart and audio beside it, or returns nil to skip the song: its
// song.ini can't be loaded, or its chart can't be read (an I/O error, not a malformed chart, which
// is a song with no valid difficulty). Skipping keeps a transient read error from archiving the song.
func (s *Service) processINIFile(iniPath string) *model.Song {
	cfg, err := loadSongINI(iniPath)
	if err != nil {
		s.logger.Warn().Err(err).Str("path", iniPath).Msg("Failed to load ini file")

		return nil
	}

	section := songSection(cfg)

	album := iniValue(section, "album")
	artist := iniValue(section, "artist")
	charter := model.RemoveColorTags(iniValue(section, "charter"))
	genre := iniValue(section, "genre")
	icon := iniValue(section, "icon")
	name := iniValue(section, "name")
	year := iniValue(section, "year")

	absPath, _ := filepath.Abs(iniPath)
	parentDir := filepath.Clean(filepath.Dir(absPath))
	notesChartPath, hasChartFile := findFold(parentDir, notesChart)
	notesMidPath, hasMidFile := findFold(parentDir, notesMid)

	var chartData map[string][]string
	hasNotesChart := false
	hasNotesMid := false
	hasValidDifficulty := false

	var identicalNotes map[string][]string

	// A song has one notes file; .chart wins when both exist.
	var notesPath string
	var sequences func(string) (map[string]map[string]string, error)

	switch {
	case hasChartFile:
		hasNotesChart, notesPath, sequences = true, notesChartPath, chart.Sequences
	case hasMidFile:
		hasNotesMid, notesPath, sequences = true, notesMidPath, midi.Sequences
	}

	generated := generatedSections(section)

	if sequences != nil {
		parsed, err := sequences(notesPath)
		if _, isReadErr := errors.AsType[*fs.PathError](err); isReadErr {
			s.logger.Warn().Err(err).Str("path", notesPath).Msg("Skipping song whose chart couldn't be read")

			return nil
		}

		if err == nil && len(parsed) > 0 {
			chartData = chartedDifficulties(parsed)
			hasValidDifficulty = true
			identicalNotes = findIdenticalNotes(withoutSections(parsed, generated))
		}
	}

	rawInstruments := "{}"

	if chartData != nil {
		if b, err := json.Marshal(chartData); err == nil {
			rawInstruments = string(b)
		}
	}

	audioCodec, audioBitrate := s.probeSongBitrate(parentDir)

	var hash string
	if notesPath != "" {
		hash = chartHash(notesPath)
	}

	return &model.Song{
		Directory:          parentDir,
		Artist:             artist,
		Name:               name,
		Album:              album,
		Genre:              genre,
		Year:               year,
		Icon:               icon,
		Charter:            charter,
		HasNotesChart:      hasNotesChart,
		HasNotesMid:        hasNotesMid,
		HasValidDifficulty: hasValidDifficulty,
		AudioCodec:         audioCodec,
		AudioBitrate:       audioBitrate,
		ChartHash:          hash,
		IdenticalNotes:     identicalNotes,
		Generated:          generated,
		DownloadHash:       iniValue(section, downloadHashKey),
		DownloadSource:     model.Source(iniValue(section, downloadSourceKey)),
		DownloadURL:        iniValue(section, downloadURLKey),
		Instruments:        chartData,
		RawInstruments:     rawInstruments,
	}
}

// scanLibraries scans the toScan libraries' folders together, ranking duplicates by libraries' settings.
func (s *Service) scanLibraries(ctx context.Context, settings *model.Settings, libraries []*model.Library, toScan []*model.Library) *model.ScanResults {
	libMap := mapLibraries(libraries)
	results := &model.ScanResults{ValidSongs: []*model.Song{}, InvalidSongs: []*model.Song{}}

	for _, library := range toScan {
		// A library that was never synced has nothing on disk.
		if library.Path == "" {
			continue
		}

		if err := s.scanSingleLibrary(ctx, settings, library, false, results); err != nil {
			s.logger.Error().Err(err).Str("libraryID", library.ID).Msg("Failed to scan library")
			results.Unavailable = append(results.Unavailable, library.Name)
		}
	}

	results.SongsToArchive = identifySongsToArchive(settings, results.ValidSongs, results.InvalidSongs, libMap, cleanedLocally)

	// A synced remote or server folder is loaded by Clone Hero too, so it's compared against for
	// duplicates, but its songs aren't this scan's: a remote library isn't this CMM's to clean, and a
	// server library is scanned on its server.
	notLocal := func(song *model.Song) bool { return !cleanedLocally(libMap[song.LibraryID]) }
	results.ValidSongs = slices.DeleteFunc(results.ValidSongs, notLocal)
	results.InvalidSongs = slices.DeleteFunc(results.InvalidSongs, notLocal)

	return results
}

// scanSingleLibrary parses every song under the library (and, with includeArchive, its archive root)
// into results. Each song's directory is stored relative to the root it was found under, and Archived
// records which root that was, matching how FindSongsByLibraryID resolves them.
func (s *Service) scanSingleLibrary(ctx context.Context, settings *model.Settings, library *model.Library, includeArchive bool, results *model.ScanResults) error {
	absRootDir, err := absClean(library.Path)
	if err != nil {
		return err
	}

	archivePath, err := getArchivePath(library)
	if err != nil {
		return err
	}

	absArchiveDir, err := absClean(archivePath)
	if err != nil {
		return err
	}

	// A symlinked root walks as a single file, so the walk starts at its target. Stored song folders
	// keep the unresolved root, so lookups translate them.
	realRoot, err := filepath.EvalSymlinks(absRootDir)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", absRootDir, err)
	}

	realArchive := absArchiveDir
	if resolved, err := filepath.EvalSymlinks(absArchiveDir); err == nil {
		realArchive = resolved
	}

	iniFiles, unreadable, err := s.collectScanFiles(realRoot, realArchive, false)
	if err != nil {
		return err
	}

	if includeArchive && dirExists(realArchive) {
		archivedINIs, archivedUnreadable, err := s.collectScanFiles(realArchive, "", true)
		if err != nil {
			return err
		}

		iniFiles = append(iniFiles, archivedINIs...)
		unreadable = append(unreadable, archivedUnreadable...)
	}

	dbSongs, err := s.songRows(ctx, library.ID, nil)
	if err != nil {
		return err
	}

	dbSongsByDir := mapSongsByWalkDir(dbSongs, [][2]string{{absArchiveDir, realArchive}, {absRootDir, realRoot}})

	jobs := make(chan foundINI, len(iniFiles))
	resChan := make(chan parsedSong, len(iniFiles))

	for range runtime.NumCPU() {
		go func() {
			for file := range jobs {
				if ctx.Err() != nil {
					resChan <- parsedSong{}

					continue
				}

				resChan <- s.parseScanned(file, library.ID, dbSongsByDir)
			}
		}()
	}

	for _, file := range iniFiles {
		jobs <- file
	}

	close(jobs)

	seenDirs := make(map[string]bool, len(iniFiles))

	for range iniFiles {
		res := <-resChan
		if res.song == nil {
			// A skipped song's folder is kept like an unreadable one, so its row survives the index.
			unreadable = append(unreadable, res.absDir)

			continue
		}

		if seenDirs[res.absDir] {
			continue
		}

		seenDirs[res.absDir] = true

		if reason := invalidReason(settings, res.song); reason != "" {
			res.song.MoveReason = reason
			results.InvalidSongs = append(results.InvalidSongs, res.song)
		} else {
			results.ValidSongs = append(results.ValidSongs, res.song)
		}
	}

	kept, err := keepUnreadable(library, dbSongsByDir, unreadable)
	if err != nil {
		return err
	}

	results.ValidSongs = append(results.ValidSongs, kept...)

	return ctx.Err() //nolint:wrapcheck // Cancellation passes through unwrapped.
}

// withoutSections returns sequences minus the named chart sections. Generated difficulties are dropped
// before judging identical notes: reducing a sparse Expert part can leave every difficulty the same.
func withoutSections(sequences map[string]map[string]string, sections []string) map[string]map[string]string {
	if len(sections) == 0 {
		return sequences
	}

	kept := make(map[string]map[string]string, len(sequences))
	for inst, diffs := range sequences {
		kept[inst] = maps.Clone(diffs)
	}

	for _, section := range sections {
		if diff, inst, ok := chart.SectionParts(section); ok {
			delete(kept[inst], diff)
		}
	}

	return kept
}
