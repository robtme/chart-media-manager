package logic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/chart-media-manager/pkg/onyx"
)

const (
	// deliverLocal moves them into the library's folder.
	deliverLocal delivery = iota
	// deliverUpload sends them to a server library.
	deliverUpload
	// deliverUploadRaw sends them to a server library that converts Rock Band packages itself, so
	// they're uploaded unconverted.
	deliverUploadRaw
)

// delivery is where ingest sends the songs it stages.
type delivery int

// ingestSource is one inbound item. stage fetches it into an empty dir; finish, when set, runs on the
// prepared song (a download applies its search result's metadata); converting, when set, brackets an
// Onyx conversion.
type ingestSource struct {
	converting func(active bool)
	finish     func(dir string) error
	name       string
	stage      func(ctx context.Context, dir string) error
}

// downloadSong writes a remote or server library's song archive to dst.
type downloadSong func(ctx context.Context, songID string, dst io.Writer) error

// archiveIngested archives what a cleanup of library would among songs just delivered to it
// (absolute directories): the invalid ones, and the worse copy of each duplicate they form, which may
// be an existing song. It returns the delivered songs it archived. Only local libraries are cleaned
// here: a remote one is read-only, and a server one is cleaned on its server.
func (s *Service) archiveIngested(ctx context.Context, settings *model.Settings, library *model.Library, delivered []*model.Song) ([]*model.Song, error) {
	if len(delivered) == 0 || !cleanedLocally(library) {
		return nil, nil
	}

	rows, err := s.songRows(ctx, library.ID, new(false))
	if err != nil {
		return nil, fmt.Errorf("find library songs: %w", err)
	}

	byDir := make(map[string]*model.Song, len(delivered))
	for _, song := range delivered {
		byDir[filepath.Clean(song.Directory)] = song
	}

	var existing, invalid, valid []*model.Song

	for _, row := range rows {
		song, ok := byDir[filepath.Clean(row.Directory)]
		if !ok {
			existing = append(existing, row)

			continue
		}

		// The parsed song carries what the scan records but the DB doesn't (IdenticalNotes).
		song.ID, song.LibraryID, song.AddedAt = row.ID, row.LibraryID, row.AddedAt
		if reason := invalidReason(settings, song); reason != "" {
			song.MoveReason = reason
			invalid = append(invalid, song)
		} else {
			valid = append(valid, song)
		}
	}

	// Only existing songs a delivered one duplicates are in question; the rest wait for a cleanup.
	keys := make(map[string]bool, len(valid))
	for _, song := range valid {
		keys[model.SongKey(song.Artist, song.Name, "")] = true
	}

	for _, row := range existing {
		if keys[model.SongKey(row.Artist, row.Name, "")] {
			valid = append(valid, row)
		}
	}

	var archived []*model.Song

	for _, song := range identifySongsToArchive(settings, valid, invalid, mapLibraries([]*model.Library{library}), cleanedLocally) {
		// archiveSong takes a library-relative directory.
		var moved bool

		if song.Directory, err = songRelDir(library, song); err == nil {
			moved, err = s.archiveSong(ctx, library, song)
		}

		if err != nil {
			s.logger.Error().Err(err).Str("song", song.Name).Msg("Failed to archive ingested song")

			continue
		}

		if moved && slices.Contains(delivered, song) {
			archived = append(archived, song)
		}
	}

	return archived, nil
}

// convertPackage replaces dir's contents with an Onyx-converted song unless it already holds a Clone
// Hero chart. Each source is staged into its own dir, so its largest file is the package; readmes
// and art sit beside it.
func (s *Service) convertPackage(ctx context.Context, dir string, converting func(active bool)) error {
	if hasChart(dir) {
		return nil
	}

	sourceFile, err := largestFile(dir)
	if err != nil {
		return fmt.Errorf("find source file for conversion: %w", err)
	}

	// Without Onyx, its install error alone would hide that the source simply isn't a Clone Hero song.
	onyxPath, err := s.onyxPath(ctx)
	if onyxPath == "" {
		return fmt.Errorf("no Clone Hero chart found, and Onyx isn't available to convert %s: %w", filepath.Base(sourceFile), err)
	}

	// A sibling, so the result can be renamed over dir.
	converted, err := os.MkdirTemp(filepath.Dir(dir), ".cmm-onyx-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(converted)

	s.logger.Info().Str("file", filepath.Base(sourceFile)).Msg("Converting song with Onyx")

	if converting != nil {
		converting(true)
		defer converting(false)
	}

	if err = onyx.Convert(ctx, onyxPath, sourceFile, converted); err != nil {
		return fmt.Errorf("onyx conversion: %w", err)
	}

	if err = os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove source package: %w", err)
	}

	if err = os.Rename(converted, dir); err != nil {
		return fmt.Errorf("move converted song: %w", err)
	}

	return nil
}

// deliverSongs moves each song folder under root to where moveIntoLibrary puts it and indexes it, then
// archives what a cleanup of the library would.
func (s *Service) deliverSongs(ctx context.Context, settings *model.Settings, library *model.Library, root string) (*model.IngestResult, error) {
	iniPaths, err := findSongINIs(root)
	if err != nil {
		return nil, err
	}

	// Once a song is moved, it's indexed and judged even when the caller cancelled, so the folder,
	// the DB and the cleanup rules agree.
	ctx = context.WithoutCancel(ctx)

	var delivered []*model.Song

	var errs []error

	var failed []string

	for _, iniPath := range iniPaths {
		song := s.processINIFile(iniPath)
		if song == nil {
			continue
		}

		destDir, err := s.moveIntoLibrary(library, filepath.Dir(iniPath), song)
		if err != nil {
			s.logger.Error().Err(err).Str("from", filepath.Dir(iniPath)).Msg("Failed to move song")
			errs = append(errs, fmt.Errorf("move song: %w", err))
			failed = append(failed, fmt.Sprintf("%s - %s: %v", song.Artist, song.Name, err))

			continue
		}

		if err = s.indexSongs(ctx, library.ID, destDir); err != nil {
			s.logger.Error().Err(err).Str("dir", destDir).Msg("Failed to index song")
			errs = append(errs, fmt.Errorf("index song: %w", err))
			failed = append(failed, fmt.Sprintf("%s - %s: %v", song.Artist, song.Name, err))

			continue
		}

		song.Directory = destDir
		delivered = append(delivered, song)
	}

	archived, err := s.archiveIngested(ctx, settings, library, delivered)

	result := &model.IngestResult{Added: len(delivered) - len(archived), Failed: failed}
	for _, song := range archived {
		result.Archived = append(result.Archived, fmt.Sprintf("%s - %s: %s", song.Artist, song.Name, song.MoveReason))
		result.ArchivedReasons = append(result.ArchivedReasons, song.MoveReason)
	}

	if len(delivered) == 0 && len(errs) > 0 {
		return result, errors.Join(errs...)
	}

	return result, err
}

// downloadedSource stages a song archive downloaded from a remote or server library's source, spooled to a
// file beside dir so a song with video never sits whole in memory.
func downloadedSource(song *model.Song, download downloadSong) ingestSource {
	return ingestSource{name: song.Name, stage: func(ctx context.Context, dir string) error {
		spool := dir + ".tar.zst"
		defer os.Remove(spool)

		file, err := os.Create(spool)
		if err != nil {
			return fmt.Errorf("create download file: %w", err)
		}

		err = download(ctx, song.ID, file)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}

		if err != nil {
			return fmt.Errorf("download remote song: %w", err)
		}

		if err = archive.ExtractFile(spool, dir); err != nil {
			return fmt.Errorf("extract remote song: %w", err)
		}

		return nil
	}}
}

// hasChart reports whether dir holds a Clone Hero song: a song.ini or a chart, which a download's
// metadata step can give a song.ini.
func hasChart(dir string) bool {
	found := false

	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // An unreadable entry just isn't a chart.
		}

		switch strings.ToLower(d.Name()) {
		case songINI, notesChart, notesMid:
			found = true

			return filepath.SkipAll
		}

		return nil
	})

	return found
}

// ingest stages, prepares and delivers every inbound song (see CLAUDE.md "Ingestion"). A non-nil cleanup
// replaces this instance's cleanup rules. A failed source is skipped, and the failures are returned only
// when nothing was added.
func (s *Service) ingest(ctx context.Context, library *model.Library, to delivery, cleanup *model.CleanupSettings, sources []ingestSource) (*model.IngestResult, error) {
	result := &model.IngestResult{}
	if len(sources) == 0 {
		return result, nil
	}

	tempDir, err := os.MkdirTemp("", "cmm-ingest-*")
	if err != nil {
		return nil, fmt.Errorf("create temp directory: %w", err)
	}
	defer os.RemoveAll(tempDir)

	var failed []string

	var stageErrs []error

	staged := make([]string, 0, len(sources))

	for i, source := range sources {
		// One folder per source, or two songs would extract over each other.
		dir := filepath.Join(tempDir, strconv.Itoa(i))
		if err = s.stageSource(ctx, source, dir, to != deliverUploadRaw); err != nil {
			// Cancelling fails every source left; that's not worth logging.
			if ctx.Err() == nil {
				s.logger.Error().Err(err).Str("source", source.name).Msg("Failed to stage song")
			}

			// A lone source's caller already knows which song it is, so only a batch names it.
			if len(sources) > 1 {
				err = fmt.Errorf("%s: %w", source.name, err)
			}

			stageErrs = append(stageErrs, err)
			failed = append(failed, source.name)

			_ = os.RemoveAll(dir)

			continue
		}

		staged = append(staged, dir)
	}

	if len(staged) > 0 {
		if to != deliverLocal {
			result, err = s.uploadDirs(ctx, library, cleanup, staged)
		} else {
			result, err = s.deliverSongs(ctx, s.settings.Load().WithCleanup(cleanup), library, tempDir)
		}

		if err != nil {
			return result, err
		}
	}

	result.Failed = append(failed, result.Failed...)

	if result.Added > 0 || len(result.Archived) > 0 {
		return result, nil
	}

	if len(stageErrs) > 0 {
		return result, errors.Join(stageErrs...)
	}

	return result, errNoSongs
}

// largestFile returns the biggest file under dir.
func largestFile(dir string) (string, error) {
	var largest string
	var largestSize int64

	if err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}

		if largest == "" || info.Size() > largestSize {
			largest, largestSize = path, info.Size()
		}

		return nil
	}); err != nil {
		return "", fmt.Errorf("walk %s: %w", dir, err)
	}

	if largest == "" {
		return "", errors.New("no file found to convert")
	}

	return largest, nil
}

// moveIntoLibrary moves songDir to a free folder where the organization pattern puts the song, or an
// "Artist - Name" folder under the library's download folder when the pattern can't place it alone.
func (s *Service) moveIntoLibrary(library *model.Library, songDir string, song *model.Song) (string, error) {
	// One lock for every delivery, so concurrent syncs can't claim the same free folder name.
	s.deliverMu.Lock()
	defer s.deliverMu.Unlock()

	pattern := s.settings.Load().FolderOrganizationPattern
	relPath := formatFolderName(pattern, song)
	target := filepath.Join(library.Path, relPath)

	// A pattern the song fills nothing of, or one that puts it inside another song's folder, would leave
	// two songs in one tree, and deleting the outer song would delete both.
	if relPath == formatFolderName(pattern, &model.Song{}) || insideSong(library.Path, target) {
		target = filepath.Join(library.Path, model.DownloadFolder, archive.SafeName(fmt.Sprintf("%s - %s", song.Artist, song.Name)))
	}

	return s.moveToFreeDir(songDir, target)
}

// insideSong reports whether a folder between root and dir, both excluded, already holds a song.
func insideSong(root string, dir string) bool {
	for parent := filepath.Dir(dir); parent != root && isWithin(root, parent); parent = filepath.Dir(parent) {
		if _, err := os.Stat(filepath.Join(parent, songINI)); err == nil {
			return true
		}
	}

	return false
}

// pathSources stages local files and folders: folders are copied, archives extracted, and anything
// else (a game package) saved whole for conversion. The originals are never modified.
func pathSources(paths []string) []ingestSource {
	sources := make([]ingestSource, len(paths))

	for i, path := range paths {
		sources[i] = ingestSource{name: filepath.Base(path), stage: func(_ context.Context, dir string) error {
			info, err := os.Stat(path)
			if err != nil {
				return fmt.Errorf("stat: %w", err)
			}

			if info.IsDir() {
				if err = copyDir(path, dir); err != nil {
					return fmt.Errorf("copy directory: %w", err)
				}

				return nil
			}

			if err = archive.ExtractOrSaveFile(path, dir, filepath.Base(path)); err != nil {
				return fmt.Errorf("extract: %w", err)
			}

			return nil
		}}
	}

	return sources
}

// stageSource fetches one source into dir and prepares it: converted when it is a game package, tidied
// per the settings, given generated difficulties, then finished by the source. convert is false for a
// server that converts packages itself.
func (s *Service) stageSource(ctx context.Context, source ingestSource, dir string, convert bool) error {
	if err := source.stage(ctx, dir); err != nil {
		return err
	}

	// A server with Onyx converts packages itself; a chart is still prepared here like any other.
	if !convert && !hasChart(dir) {
		return nil
	}

	if err := s.convertPackage(ctx, dir, source.converting); err != nil {
		return err
	}

	settings := s.settings.Load()
	s.tidySongFiles(dir, "", settings)

	if settings.GenerateDifficulties {
		s.generateStaged(dir)
	}

	if source.finish != nil {
		return source.finish(dir)
	}

	return nil
}
