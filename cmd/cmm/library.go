package main

import (
	"context"

	"github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/internal/logic"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// CheckRemoteLibrary checks a remote library.
func (a *App) CheckRemoteLibrary(ctx context.Context, url string) error {
	return a.logic.CheckRemoteLibrary(ctx, url)
}

// CreateLibrary creates a new library and returns its ID.
func (a *App) CreateLibrary(ctx context.Context, library *model.Library) (string, error) {
	err := a.logic.CreateLibrary(ctx, library)

	return library.ID, err
}

// DeleteLibrary deletes a library, stopping its sharing server if nothing else is shared on it.
func (a *App) DeleteLibrary(ctx context.Context, id string) error {
	library, err := a.logic.FindLibraryByID(ctx, id)
	if err != nil {
		return err
	}

	if err = a.logic.DeleteLibrary(ctx, id); err != nil {
		return err
	}

	if !library.Served() {
		return nil
	}

	// The delete has committed, so a cancel must not report it failed or leave the server running.
	return a.releaseServer(context.WithoutCancel(ctx), http.ListenAddress(library))
}

// DownloadRemoteSong downloads a single song from a remote library into the local path.
func (a *App) DownloadRemoteSong(ctx context.Context, libraryID string, song *model.Song) error {
	return a.logic.DownloadRemoteSong(ctx, libraryID, song)
}

// ExecuteCleanup executes cleanup on the specified libraries (or all if none provided).
func (a *App) ExecuteCleanup(ctx context.Context, libraryIDs []string) error {
	return a.logic.ExecuteCleanup(ctx, libraryIDs, nil)
}

// ExportLibraryManifest saves a library's manifest to a JSON file the user picks and returns its path, or
// an empty string when the user cancels.
func (a *App) ExportLibraryManifest(ctx context.Context, libraryID string) (string, error) {
	path, err := a.saveJSONPath("Export Manifest", "manifest.json")
	if err != nil || path == "" {
		return "", err
	}

	return path, a.logic.ExportLibraryManifest(ctx, libraryID, path)
}

// FindLibraries finds all libraries.
func (a *App) FindLibraries(ctx context.Context) ([]*model.Library, error) {
	return a.logic.FindLibraries(ctx)
}

// GenerateLibraryDifficulties generates the missing difficulties of every song in a library that lacks
// some, regenerating those generated before.
func (a *App) GenerateLibraryDifficulties(ctx context.Context, libraryID string) error {
	progress, done := a.progressEmitter(eventDifficultyProgress, libraryID)
	defer done()

	return a.logic.GenerateLibraryDifficulties(ctx, libraryID, progress)
}

// IdentifySongsToArchive identifies which songs should be archived from the given list.
func (a *App) IdentifySongsToArchive(ctx context.Context, songs []*model.Song, invalidSongs []*model.Song) ([]*model.Song, error) {
	return a.logic.IdentifySongsToArchive(ctx, songs, invalidSongs)
}

// ImportLibraryManifest queues the songs of a manifest file the user picks for download into a
// library. It returns nil when the user cancels.
func (a *App) ImportLibraryManifest(ctx context.Context, libraryID string) (*model.ManifestImportResult, error) {
	path, err := a.openJSONPath("Import Manifest")
	if err != nil || path == "" {
		return nil, err
	}

	return a.logic.ImportLibraryManifest(ctx, libraryID, path)
}

// ImportSongsToLibrary imports song files/archives from the given disk paths into a library.
func (a *App) ImportSongsToLibrary(ctx context.Context, libraryID string, paths []string) (*model.IngestResult, error) {
	return a.logic.ImportSongsToLibrary(ctx, libraryID, paths, nil)
}

// IndexLibrary indexes a library.
func (a *App) IndexLibrary(ctx context.Context, libraryID string) error {
	return a.logic.IndexLibrary(ctx, libraryID)
}

// OrganizeLibrary organizes a library.
func (a *App) OrganizeLibrary(ctx context.Context, libraryID string) error {
	return a.logic.OrganizeLibrary(ctx, libraryID)
}

// PreviewFolderName shows the folder organizing would create for a sample song with pattern.
func (a *App) PreviewFolderName(pattern string) string {
	return logic.PreviewFolderName(pattern)
}

// RemoveLibraryGeneratedDifficulties removes every generated difficulty in a library.
func (a *App) RemoveLibraryGeneratedDifficulties(ctx context.Context, libraryID string) error {
	progress, done := a.progressEmitter(eventDifficultyProgress, libraryID)
	defer done()

	return a.logic.RemoveLibraryGeneratedDifficulties(ctx, libraryID, progress)
}

// ScanLibrary lists what a cleanup of the given libraries (every library when none) would archive.
func (a *App) ScanLibrary(ctx context.Context, libraryIDs []string) (*model.ScanResults, error) {
	return a.logic.ScanLibrary(ctx, libraryIDs, nil)
}

// StopSync stops library synchronization.
func (a *App) StopSync(libraryID string) error {
	return a.logic.StopSync(libraryID)
}

// SyncLibrary synchronizes a library.
func (a *App) SyncLibrary(ctx context.Context, libraryID string, force bool) error {
	progress, done := a.progressEmitter(eventSyncProgress, libraryID)
	defer done()

	return a.logic.SyncLibrary(ctx, libraryID, force, progress)
}

// UpdateLibrary updates a library.
func (a *App) UpdateLibrary(ctx context.Context, library *model.Library) error {
	return a.logic.UpdateLibrary(ctx, library)
}
