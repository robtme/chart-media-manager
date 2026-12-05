package main

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/deezer"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/chart-media-manager/pkg/rhythmverse"
)

// LastFMLibraryArtists samples the artists in a Last.fm user's library.
func (a *App) LastFMLibraryArtists(ctx context.Context, user string) ([]string, error) {
	return a.logic.LastFMLibraryArtists(ctx, user)
}

// LatestCharts lists the newest charts from every source; refresh skips the hourly cache.
func (a *App) LatestCharts(ctx context.Context, scope model.SearchScope, refresh bool) (*model.SearchResponse, error) {
	return a.logic.LatestCharts(ctx, scope, refresh)
}

// LibraryArtists picks a random mix of the artists in any library: local, remote or on a server.
func (a *App) LibraryArtists(ctx context.Context, libraryID string) ([]string, error) {
	return a.logic.LibraryArtists(ctx, libraryID)
}

// Search searches the requested chart sources (every source by default).
func (a *App) Search(ctx context.Context, scope model.SearchScope, request model.SearchRequest) (*model.SearchResponse, error) {
	return a.logic.Search(ctx, scope, request)
}

// SearchDeezerPreviews searches Deezer for song previews; its API has no CORS, so the UI can't call it.
func (a *App) SearchDeezerPreviews(ctx context.Context, term string) ([]deezer.Track, error) {
	return a.logic.SearchDeezerPreviews(ctx, term)
}

// SearchRhythmVerseAlbums searches for albums on RhythmVerse.
func (a *App) SearchRhythmVerseAlbums(ctx context.Context, text string) (*rhythmverse.AlbumResponse, error) {
	return a.logic.SearchRhythmVerseAlbums(ctx, text)
}

// SpotifyPlaylistArtists returns the artists of a public Spotify playlist.
func (a *App) SpotifyPlaylistArtists(ctx context.Context, link string) ([]string, error) {
	return a.logic.SpotifyPlaylistArtists(ctx, link)
}

// YouTubePlaylistArtists returns the artists of a public YouTube playlist.
func (a *App) YouTubePlaylistArtists(ctx context.Context, link string) ([]string, error) {
	return a.logic.YouTubePlaylistArtists(ctx, link)
}
