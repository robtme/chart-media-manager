package logic

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// defaultArchiveDir is the folder under the config dir holding each library's archive by default.
const defaultArchiveDir = "archived"

// CreateLibrary creates a library and indexes it in the background. A server library is created on its
// server, from library.ServerLibrary's settings, then given its row here.
func (s *Service) CreateLibrary(ctx context.Context, library *model.Library) error {
	if err := absLibraryPaths(library); err != nil {
		return err
	}

	if library.Type == model.LibraryServer {
		return s.createServerLibrary(ctx, library)
	}

	if err := validateArchivePath(library); err != nil {
		return err
	}

	// A remote library syncs into its path, so it must be writable too.
	if err := s.checkLibraryFolder(ctx, library, ""); err != nil {
		return err
	}

	mintShareToken(library)

	// The DB layer generates the ID (UUIDv7) unless one is already set (e.g. remote libraries).
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateLibrary(ctx, library)
	}); err != nil {
		return fmt.Errorf("create library: %w", err)
	}

	// The request context ends with the request; indexing outlives it, until Shutdown.
	s.background.Go(func() {
		if err := s.indexFolder(s.ctx, library.ID); err != nil {
			s.logger.Error().Err(err).Str("libraryID", library.ID).Msg("Failed to index library after creation")
		}
	})

	return nil
}

// DeleteLibrary deletes a library; its files stay on disk, apart from a default archive. A server library is deleted on its server.
func (s *Service) DeleteLibrary(ctx context.Context, id string) error {
	library, err := s.FindLibraryByID(ctx, id)
	if err != nil {
		return err
	}

	if library.Type == model.LibraryServer {
		if err = s.deleteServerLibrary(ctx, library); err != nil {
			return err
		}
	}

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.DeleteLibrary(ctx, id)
	}); err != nil {
		return fmt.Errorf("delete library: %w", err)
	}

	// The default archive lives under the config dir where nothing else points at it, so it goes with
	// the library; a chosen archive folder is the user's to keep.
	if library.Type == model.LibraryLocal && library.ArchivePath == "" {
		archiveDir, archiveErr := getArchivePath(library)
		if archiveErr == nil {
			archiveErr = os.RemoveAll(archiveDir)
		}

		if archiveErr != nil {
			s.logger.Warn().Err(archiveErr).Str("libraryID", id).Msg("Failed to delete the library's archive")
		}
	}

	s.forgetLibrary(library)

	return nil
}

// FindLibraries finds all libraries.
func (s *Service) FindLibraries(ctx context.Context) ([]*model.Library, error) {
	var libraries []*model.Library

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		libraries, err = tx.FindLibraries(ctx, nil)

		return err
	}); err != nil {
		return nil, fmt.Errorf("find libraries: %w", err)
	}

	for _, library := range libraries {
		s.describeLibrary(library)
	}

	return libraries, nil
}

// FindLibraryByID finds a library.
func (s *Service) FindLibraryByID(ctx context.Context, id string) (*model.Library, error) {
	var library *model.Library

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		library, err = tx.FindLibraryByID(ctx, id)

		return err
	}); err != nil {
		return nil, fmt.Errorf("find library: %w", err)
	}

	return s.describeLibrary(library), nil
}

// SetLibraryShared marks a library shared or unshared and returns the saved library. Sharing mints
// the token on first share; unsharing keeps it, so sharing again hands out the same URL while the
// middleware rejects it as soon as Shared is false. Serving the library is the caller's job.
func (s *Service) SetLibraryShared(ctx context.Context, libraryID string, shared bool) (*model.Library, error) {
	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return nil, err
	}

	if shared && !library.Capabilities.Share {
		return nil, model.ErrLibraryUnsupported
	}

	library.Shared = shared
	mintShareToken(library)

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.UpdateLibrary(ctx, library)
	}); err != nil {
		return nil, fmt.Errorf("update library: %w", err)
	}

	return library, nil
}

// UpdateLibrary updates a library, moving its archive when the archive root changes. A server library's
// settings there are updated from library.ServerLibrary, when given. Type and sharing are kept as saved:
// only SetLibraryShared changes sharing, so a save from a stale copy can't start or stop it.
func (s *Service) UpdateLibrary(ctx context.Context, library *model.Library) error {
	existing, err := s.FindLibraryByID(ctx, library.ID)
	if err != nil {
		return err
	}

	if err = absLibraryPaths(library); err != nil {
		return err
	}

	if existing.Type == model.LibraryServer {
		return s.updateServerLibrary(ctx, existing, library)
	}

	library.Type, library.Shared, library.Token = existing.Type, existing.Shared, existing.Token

	// Everything the commit could refuse is checked before relocateArchive moves files on disk.
	if err = library.Validate(); err != nil {
		return fmt.Errorf("validate library: %w", err)
	}

	if err = validateArchivePath(library); err != nil {
		return err
	}

	pathChanged := existing.Path != library.Path

	if pathChanged {
		if err = s.checkLibraryFolder(ctx, library, library.ID); err != nil {
			return err
		}
	}

	oldArchive, err := getArchivePath(existing)
	if err != nil {
		return err
	}

	newArchive, err := getArchivePath(library)
	if err != nil {
		return err
	}

	if err = s.relocateArchive(oldArchive, newArchive); err != nil {
		return fmt.Errorf("relocate archive: %w", err)
	}

	// The archive has moved, so the row must follow even when the caller gives up.
	ctx = context.WithoutCancel(ctx)

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.UpdateLibrary(ctx, library)
	}); err != nil {
		return fmt.Errorf("update library: %w", err)
	}

	// The old link's cached catalog and ETag would answer for the new one.
	if existing.URL != library.URL {
		s.forgetLibrary(existing)
	}

	if pathChanged {
		// The request context ends with the request; indexing outlives it, until Shutdown.
		s.background.Go(func() {
			if err := s.indexFolder(s.ctx, library.ID); err != nil {
				s.logger.Error().Err(err).Str("libraryID", library.ID).Msg("Failed to index library after path change")
			}
		})
	}

	return nil
}

// absLibraryPaths stores a library's folders absolute: song directories are joined onto them, so a
// relative path (the CLI's `--path ./songs`) would resolve against whatever the cwd is later.
func absLibraryPaths(library *model.Library) error {
	for _, path := range []*string{&library.Path, &library.ArchivePath} {
		if *path == "" {
			continue
		}

		abs, err := absClean(*path)
		if err != nil {
			return err
		}

		*path = abs
	}

	return nil
}

// checkLibraryFolder checks the folder of library can be used: see checkLibraryPath, and for a library
// that syncs into it, see checkSyncFolder.
func (s *Service) checkLibraryFolder(ctx context.Context, library *model.Library, excludeID string) error {
	if err := s.checkLibraryPath(ctx, library.Path, excludeID); err != nil {
		return err
	}

	if library.WithCapabilities().Capabilities.Sync {
		return checkSyncFolder(library.Path)
	}

	return nil
}

// checkLibraryPath checks a library folder can be used: it's writable (created if missing) and no other
// library than excludeID uses it. An empty path, a server library that isn't synced, passes.
func (s *Service) checkLibraryPath(ctx context.Context, path string, excludeID string) error {
	if path == "" {
		return nil
	}

	if err := checkWritePermission(path); err != nil {
		return fmt.Errorf("check write permission: %w", err)
	}

	inUse, err := s.isPathInUse(ctx, path, excludeID)
	if err != nil {
		return fmt.Errorf("check path in use: %w", err)
	}

	if inUse {
		return model.ErrLibraryPathInUse
	}

	return nil
}

// checkSyncFolder refuses a folder that already holds songs as the one a remote or server library syncs
// into: a sync indexes them as the library's, then deletes every one its source doesn't list.
func checkSyncFolder(path string) error {
	if path == "" {
		return nil
	}

	found, err := hasSongINI(path)
	if err != nil {
		return fmt.Errorf("check sync folder: %w", err)
	}

	if found {
		return model.ErrLibraryPathHasSongs
	}

	return nil
}

// checkWritePermission ensures the directory exists (creating it and any missing parents, like
// mkdir -p) and that the application can write to it.
func checkWritePermission(path string) error {
	if err := os.MkdirAll(path, archive.DirMode); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	// Creating a file is the only write check that holds across platforms and ACLs.
	tmpFile, err := os.CreateTemp(path, ".cmm-write-test")
	if err != nil {
		return fmt.Errorf("directory is not writable: %w", err)
	}

	_ = tmpFile.Close()
	_ = os.Remove(tmpFile.Name())

	return nil
}

// describeLibrary fills in what logic works out about a library rather than stores, and returns it.
func (s *Service) describeLibrary(library *model.Library) *model.Library {
	if library.Type == model.LibraryServer {
		s.serverMu.Lock()
		if serverLib := s.serverLibraries[library.ServerID][library.ServerLibraryID]; serverLib != nil {
			copied := *serverLib
			library.ServerLibrary = &copied
		}
		s.serverMu.Unlock()
	}

	return library.WithCapabilities()
}

// getArchivePath returns the library's archive root: its own setting, else a per-library folder in
// the app config dir, outside the library so a rescan never picks archived songs back up.
func getArchivePath(library *model.Library) (string, error) {
	if library.ArchivePath != "" {
		return library.ArchivePath, nil
	}

	configDir, err := ConfigDir()
	if err != nil {
		return "", fmt.Errorf("find config dir: %w", err)
	}

	return filepath.Join(configDir, defaultArchiveDir, library.ID), nil
}

// isPathInUse checks if a path is, contains or sits inside another library's folder. Server-library rows
// without a synced path are skipped.
func (s *Service) isPathInUse(ctx context.Context, path string, excludeID string) (bool, error) {
	libraries, err := s.FindLibraries(ctx)
	if err != nil {
		return false, err
	}

	if _, err = absClean(path); err != nil {
		return false, err
	}

	for _, lib := range libraries {
		if lib.ID == excludeID || lib.Path == "" {
			continue
		}

		if overlapping, overlapErr := overlaps(path, lib.Path); overlapErr == nil && overlapping {
			return true, nil
		}
	}

	return false, nil
}

// mintShareToken gives a shared library its share token the first time it's shared. The token survives
// unsharing, so sharing again hands out the same URL.
func mintShareToken(library *model.Library) {
	if library.Shared && library.Token == "" {
		library.Token = rand.Text()
	}
}

// relocateArchive moves an existing archive tree when a library's archive root changes, since
// archived rows are stored relative to that root and would otherwise point at nothing.
func (s *Service) relocateArchive(from string, to string) error {
	absFrom, err := absClean(from)
	if err != nil {
		return err
	}

	absTo, err := absClean(to)
	if err != nil {
		return err
	}

	if absFrom == absTo || !dirExists(absFrom) {
		return nil
	}

	if entries, readErr := os.ReadDir(absTo); readErr == nil {
		if len(entries) > 0 {
			return fmt.Errorf("new archive path %s is not empty", absTo)
		}

		if err = os.Remove(absTo); err != nil {
			return fmt.Errorf("remove empty archive directory: %w", err)
		}
	}

	if err = os.MkdirAll(filepath.Dir(absTo), archive.DirMode); err != nil {
		return fmt.Errorf("create archive parent: %w", err)
	}

	if err = s.moveDir(absFrom, absTo); err != nil {
		return fmt.Errorf("move archive: %w", err)
	}

	return nil
}

// validateArchivePath rejects an archive root that overlaps the library: archived songs would be
// rescanned as library songs, and deleting the archive could delete the library.
func validateArchivePath(library *model.Library) error {
	if library.ArchivePath == "" || library.Path == "" {
		return nil
	}

	overlapping, err := overlaps(library.ArchivePath, library.Path)
	if err != nil {
		return err
	}

	if overlapping {
		return model.ErrLibraryArchiveOverlap
	}

	return nil
}
