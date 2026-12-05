package logic

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// numberedSuffix is what follows the '(' of the " (n)" that uniqueDir adds to a taken folder name.
var numberedSuffix = regexp.MustCompile(`^\d+\)$`)

// OrganizeLibrary organizes a library by moving songs to folders based on a pattern.
func (s *Service) OrganizeLibrary(ctx context.Context, libraryID string) error {
	return s.organizeLibrary(ctx, libraryID, s.settings.Load().FolderOrganizationPattern)
}

// PreviewFolderName expands a folder pattern for a sample song, so the settings preview shows exactly
// the folder organizing would create.
func PreviewFolderName(pattern string) string {
	return formatFolderName(pattern, &model.Song{
		Album: "Inhuman Rampage", Artist: "DragonForce", Charter: "Neversoft", Genre: "Metal", Icon: "gh3",
		Name: "Through the Fire and Flames", Year: "2006",
	})
}

// formatFolderName expands a folder pattern such as "{artist}/{album}/{name}" for a song. Each path
// segment is sanitized separately, so metadata can add folders only where the pattern has them.
func formatFolderName(pattern string, song *model.Song) string {
	expand := strings.NewReplacer(
		"{album}", strings.TrimSpace(song.Album),
		"{artist}", strings.TrimSpace(song.Artist),
		"{charter}", strings.TrimSpace(song.Charter),
		"{genre}", strings.TrimSpace(song.Genre),
		"{icon}", prettyIconName(song.Icon),
		"{name}", strings.TrimSpace(song.Name),
		// Saved patterns may still use {source}, which means the same as {icon}.
		"{source}", prettyIconName(song.Icon),
		"{year}", strings.TrimSpace(song.Year),
	)

	var parts []string

	for _, segment := range strings.FieldsFunc(pattern, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part := archive.SafeName(expand.Replace(segment)); part != "" {
			parts = append(parts, part)
		}
	}

	return filepath.Join(parts...)
}

// organizeLibrary is OrganizeLibrary with an explicit pattern, so a cleanup can apply its own. Each song's
// row follows its move at once, so a failure part way leaves every moved song indexed where it is; the
// returned error joins the songs that failed.
func (s *Service) organizeLibrary(ctx context.Context, libraryID string, pattern string) error {
	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return err
	}

	// A remote or server library has songs here only once it syncs into a folder; without one, an empty
	// path would resolve to the working directory and its empty folders would be deleted.
	if !library.Capabilities.Organize {
		return model.ErrLibraryUnsupported
	}

	// Indexing rewrites every row, so it can't run while songs move.
	defer s.lockIndex(libraryID)()

	songs, err := s.songRows(ctx, libraryID, nil)
	if err != nil {
		return err
	}

	absLibPath, err := absClean(library.Path)
	if err != nil {
		return err
	}

	// The folders move even when the caller gives up, so their rows must follow.
	ctx = context.WithoutCancel(ctx)

	var failed []error

	for _, song := range songs {
		if song.Directory == "" || song.Archived {
			continue
		}

		newRelPath := formatFolderName(pattern, song)
		if newRelPath == "" {
			continue
		}

		absCurrentPath := filepath.Clean(song.Directory)
		absNewPath := filepath.Join(absLibPath, newRelPath)

		// A song.ini at the library root would mean moving the library into itself.
		if absCurrentPath == absLibPath {
			continue
		}

		// Both paths derive from library.Path, so they compare as-is; resolving symlinks on one side only
		// (/var vs /private/var on macOS) would hide moves into the song's own folder.
		// macOS/Windows paths are case-insensitive; avoid a no-op rename.
		if strings.EqualFold(filepath.ToSlash(absCurrentPath), filepath.ToSlash(absNewPath)) {
			continue
		}

		// A same-named song already holds the target, so this one sits at "<target> (n)"; moving it again
		// would swap their folders on every run.
		if rest, ok := strings.CutPrefix(absCurrentPath, absNewPath+" ("); ok && numberedSuffix.MatchString(rest) && dirExists(absNewPath) {
			continue
		}

		s.logger.Debug().Str("song", song.Name).Str("from", absCurrentPath).Str("to", absNewPath).Msg("Organizing song")

		if err = s.moveSong(library, song, absNewPath, false); err != nil {
			failed = append(failed, fmt.Errorf("organize %s: %w", song.Name, err))

			continue
		}

		if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.UpdateSong(ctx, song) }); err != nil {
			failed = append(failed, fmt.Errorf("update %s's directory: %w", song.Name, err))
		}
	}

	if err = s.removeEmptyDirs(library.Path); err != nil {
		s.logger.Error().Err(err).Str("path", library.Path).Msg("Failed to cleanup empty directories")
	}

	return errors.Join(failed...)
}
