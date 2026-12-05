package main

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// DeleteAllArchivedSongs deletes all archived songs in a library.
func (a *App) DeleteAllArchivedSongs(ctx context.Context, libraryID string) error {
	return a.logic.DeleteAllArchivedSongs(ctx, libraryID)
}

// DeleteSong deletes a song, active or archived, from any library.
func (a *App) DeleteSong(ctx context.Context, libraryID string, songID string) error {
	return a.logic.DeleteSong(ctx, libraryID, songID)
}

// FindSongsByLibraryID lists any library's songs: active ones, or archived ones when filter.archived is
// true. Only a local library takes the rest of the filter; the others refuse it.
func (a *App) FindSongsByLibraryID(ctx context.Context, libraryID string, filter *model.SongFilter) ([]*model.Song, error) {
	return a.logic.FindSongsByLibraryID(ctx, libraryID, filter)
}

// GenerateSongDifficulties generates the Hard, Medium and Easy parts a song's notes.chart lacks from its
// Expert ones, replacing any generated before, and returns the chart sections generated.
func (a *App) GenerateSongDifficulties(ctx context.Context, libraryID string, songID string) ([]string, error) {
	return a.logic.GenerateSongDifficulties(ctx, libraryID, songID)
}

// GetIconNames returns the game each song.ini icon code stands for.
func (a *App) GetIconNames() map[string]string {
	return a.logic.GetIconNames()
}

// GetSongAlbumArt returns a song's album art as a data URL, or an empty string if it has none.
func (a *App) GetSongAlbumArt(ctx context.Context, libraryID string, songID string) (string, error) {
	return a.logic.GetSongAlbumArt(ctx, libraryID, songID)
}

// RemoveSongGeneratedDifficulties removes the difficulties generated for a song.
func (a *App) RemoveSongGeneratedDifficulties(ctx context.Context, libraryID string, songID string) error {
	return a.logic.RemoveSongGeneratedDifficulties(ctx, libraryID, songID)
}

// RestoreAllArchived restores all archived songs in a library.
func (a *App) RestoreAllArchived(ctx context.Context, libraryID string) error {
	progress, done := a.progressEmitter(eventRestoreProgress, libraryID)
	defer done()

	return a.logic.RestoreAllArchived(ctx, libraryID, progress)
}

// RestoreSong restores an archived song to its library.
func (a *App) RestoreSong(ctx context.Context, libraryID string, songID string) error {
	return a.logic.RestoreSong(ctx, libraryID, songID)
}

// SetSongAllowlisted sets whether cleanup must never archive a song.
func (a *App) SetSongAllowlisted(ctx context.Context, libraryID string, songID string, allowlisted bool) error {
	return a.logic.SetSongAllowlisted(ctx, libraryID, songID, allowlisted)
}

// UpdateSong saves a song's editable metadata.
func (a *App) UpdateSong(ctx context.Context, libraryID string, song *model.Song) error {
	return a.logic.UpdateSong(ctx, libraryID, song)
}
