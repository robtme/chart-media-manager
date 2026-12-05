package logic

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
	"uuid"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// indexFolder updates a library's rows from the songs in its folder: a local library's, or the copies a
// remote or server library synced into one.
func (s *Service) indexFolder(ctx context.Context, libraryID string) error {
	unlock := s.lockIndex(libraryID)
	defer unlock()

	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// A library that was never synced has nothing on disk to index.
	if library.Path == "" {
		return nil
	}

	// A missing root would otherwise read as an empty library and wipe its rows.
	info, err := os.Stat(library.Path)
	if err != nil {
		return fmt.Errorf("stat library path: %w", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("library path %s is not a directory", library.Path)
	}

	var results model.ScanResults
	if err = s.scanSingleLibrary(ctx, s.settings.Load(), library, true, &results); err != nil {
		return fmt.Errorf("scan library: %w", err)
	}

	// Archived comes from where each folder lives; the scan also carries over the IDs and allowlist
	// flags of already-indexed songs, so only new songs need an ID.
	allSongs := slices.Concat(results.ValidSongs, results.InvalidSongs)

	for _, song := range allSongs {
		if song.ID == "" {
			song.ID = uuid.NewV7().String()
		}
	}

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		// The scan's copy of a flag is stale if it was toggled while the scan ran.
		current, err := tx.FindSongsByLibraryID(ctx, libraryID, nil)
		if err != nil {
			return err
		}

		allowlisted := make(map[string]bool, len(current))
		for _, row := range current {
			allowlisted[row.ID] = row.Allowlisted
		}

		for _, song := range allSongs {
			if flag, ok := allowlisted[song.ID]; ok {
				song.Allowlisted = flag
			}
		}

		if err = tx.DeleteSongsByLibraryID(ctx, libraryID); err != nil {
			return err
		}

		for _, song := range allSongs {
			song.LibraryID = libraryID

			// One invalid song must not abort indexing the rest.
			if createErr := tx.CreateSong(ctx, song); createErr != nil {
				s.logger.Warn().Err(createErr).Str("directory", song.Directory).Str("name", song.Name).Msg("Skipping song during indexing")
			}
		}

		return nil
	}); err != nil {
		return fmt.Errorf("store indexed songs: %w", err)
	}

	return nil
}

// indexSongs indexes only the songs under root (usually one download or import), keeping existing
// rows' allowlist/archived flags. Duplicates are left to Cleanup.
func (s *Service) indexSongs(ctx context.Context, libraryID string, root string) error {
	unlock := s.lockIndex(libraryID)
	defer unlock()

	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return err
	}

	absRoot, err := absClean(library.Path)
	if err != nil {
		return err
	}

	iniPaths, err := findSongINIs(root)
	if err != nil {
		return err
	}

	// Keyed by directory so case-variant song.ini files in one folder collapse to one row instead of
	// colliding on the unique (libraryID, directory) index.
	parsed := make(map[string]*model.Song, len(iniPaths))

	for _, iniPath := range iniPaths {
		song := s.processINIFile(iniPath)
		if song == nil {
			s.logger.Warn().Str("path", iniPath).Msg("Skipping unparseable song while indexing download")

			continue
		}

		if !isWithin(absRoot, song.Directory) {
			s.logger.Warn().Str("path", iniPath).Msg("Skipping song outside library while indexing download")

			continue
		}

		relDir, err := filepath.Rel(absRoot, song.Directory)
		if err != nil {
			return fmt.Errorf("relative song directory: %w", err)
		}

		song.ID = uuid.NewV7().String()
		song.LibraryID = libraryID
		song.Directory = relDir

		parsed[filepath.Clean(relDir)] = song
	}

	if len(parsed) == 0 {
		return fmt.Errorf("no songs found under %s", root)
	}

	// One transaction, so a concurrent index can't interleave between the lookup and the upserts.
	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		// Extracted archives can carry old folder times, so a download is dated by when it finished.
		now := time.Now()

		for dir, song := range parsed {
			song.AddedAt = now

			existing, err := tx.FindSongByDirectory(ctx, libraryID, dir)
			if err != nil && !errors.Is(err, model.ErrNoResult) {
				return err
			}

			if existing != nil {
				if err := tx.DeleteSong(ctx, existing.ID); err != nil {
					return err
				}

				// The same ID, so a caller holding the song (the UI, a sync) still finds it.
				song.ID = existing.ID
				song.Allowlisted = existing.Allowlisted
				song.Archived = existing.Archived
				song.AddedAt = cmp.Or(existing.AddedAt, now)
			}

			if err := tx.CreateSong(ctx, song); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return fmt.Errorf("store indexed songs: %w", err)
	}

	return nil
}

// lockIndex locks indexing of a library and returns the unlock.
func (s *Service) lockIndex(libraryID string) func() {
	mu, _ := s.indexLocks.LoadOrStore(libraryID, &sync.Mutex{})
	lock, _ := mu.(*sync.Mutex)
	lock.Lock()

	return lock.Unlock
}
