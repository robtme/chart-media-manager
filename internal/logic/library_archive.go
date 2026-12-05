package logic

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// archiveIDSuffix is the " (<uuid>)" cleanup adds to an archived folder's name. It matches any UUID, as
// the song's row ID can differ from the one the folder was archived under.
var archiveIDSuffix = regexp.MustCompile(` \([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\)$`)

// deleteArchivedRows deletes every archived song's folder and row. Only the songs' own folders are
// removed, never the archive root, which may be any user-chosen directory.
func (s *Service) deleteArchivedRows(ctx context.Context, library *model.Library) error {
	songs, err := s.findArchivedRows(ctx, library.ID)
	if err != nil {
		return err
	}

	removed := make([]string, 0, len(songs))

	failed := s.eachSong(songs, "deleted", nil, func(song *model.Song) error {
		dir, err := songAbsDir(library, song)
		if err != nil {
			return err
		}

		if err = removeSongDir(library, dir); err != nil {
			return err
		}

		removed = append(removed, song.ID)

		return nil
	})

	// The folders are gone, so their rows must go even when the caller gives up.
	ctx = context.WithoutCancel(ctx)

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		for _, id := range removed {
			if err := tx.DeleteSong(ctx, id); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return fmt.Errorf("delete from database: %w", err)
	}

	archiveDir, err := getArchivePath(library)
	if err != nil {
		return err
	}

	if dirExists(archiveDir) {
		if err = s.removeEmptyDirs(archiveDir); err != nil {
			s.logger.Warn().Err(err).Str("path", archiveDir).Msg("Failed to clean up empty archive directories")
		}
	}

	return failed
}

// eachSong applies op to every song, reporting progress when onProgress is set. A failure is logged
// and the rest still run; the error counts the failures, as done names what op does, and wraps the
// first.
func (s *Service) eachSong(songs []*model.Song, done string, onProgress model.ProgressFunc, op func(*model.Song) error) error {
	var failed []error

	for i, song := range songs {
		if onProgress != nil {
			onProgress(i+1, len(songs), song.Name)
		}

		if err := op(song); err != nil {
			s.logger.Error().Err(err).Str("songID", song.ID).Str("song", song.Name).Msg("Song not " + done)
			failed = append(failed, err)
		}
	}

	if len(failed) > 0 {
		return fmt.Errorf("%d of %d songs could not be %s: %w", len(failed), len(songs), done, failed[0])
	}

	return nil
}

// findArchivedRows returns a library's archived songs as stored (archive-relative directories).
func (s *Service) findArchivedRows(ctx context.Context, libraryID string) ([]*model.Song, error) {
	var songs []*model.Song

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		songs, err = tx.FindSongsByLibraryID(ctx, libraryID, new(true))

		return err
	}); err != nil {
		return nil, fmt.Errorf("find archived songs: %w", err)
	}

	return songs, nil
}

// restoreArchivedRows restores every archived song in a library, then re-indexes it.
func (s *Service) restoreArchivedRows(ctx context.Context, library *model.Library, onProgress model.ProgressFunc) error {
	songs, err := s.findArchivedRows(ctx, library.ID)
	if err != nil {
		return err
	}

	failed := s.eachSong(songs, "restored", onProgress, func(song *model.Song) error {
		return s.restoreSong(ctx, library, song)
	})

	// Restored folders are back in the library, so the index must run to match them.
	if err = s.indexFolder(context.WithoutCancel(ctx), library.ID); err != nil {
		return fmt.Errorf("index library: %w", err)
	}

	return failed
}

// restoreSong moves an archived song (a raw row, archive-relative) back into the library, dropping
// the " (id)" suffix cleanup added to its folder name.
func (s *Service) restoreSong(ctx context.Context, library *model.Library, song *model.Song) error {
	inArchive, err := songAbsDir(library, song)
	if err != nil {
		return err
	}

	if !dirExists(inArchive) {
		return fmt.Errorf("archived song folder %s not found", inArchive)
	}

	archivePath, err := getArchivePath(library)
	if err != nil {
		return err
	}

	relDir, err := filepath.Rel(archivePath, inArchive)
	if err != nil {
		return fmt.Errorf("relative archive path: %w", err)
	}

	if err = s.moveSong(library, song, filepath.Join(library.Path, archiveIDSuffix.ReplaceAllString(relDir, "")), false); err != nil {
		return fmt.Errorf("move directory back: %w", err)
	}

	// The folder has moved, so its row must follow even when the caller gives up.
	ctx = context.WithoutCancel(ctx)
	song.Archived = false

	// Restoring overrides cleanup, so the chart stops being hidden from searches too.
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		if err := tx.UpdateSong(ctx, song); err != nil {
			return err
		}

		return tx.DeleteBlocklistEntry(ctx, model.SongKey(song.Artist, song.Name, song.Charter))
	}); err != nil {
		return fmt.Errorf("update database: %w", err)
	}

	return nil
}
