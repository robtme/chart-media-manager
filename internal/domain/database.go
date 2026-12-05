package domain

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// Database is the top-level interface for database operations.
type Database interface {
	CommitRead(ctx context.Context, fn func(tx ReadTX) (err error)) (err error)
	CommitWrite(ctx context.Context, fn func(tx WriteTX) (err error)) (err error)
	Reset() (err error)
}

// ReadTX defines all read-only database operations.
type ReadTX interface {
	// Library operations.
	FindLibraries(ctx context.Context, filter *model.LibraryFilter) (libraries []*model.Library, err error)
	FindLibraryByID(ctx context.Context, id string) (library *model.Library, err error)

	// Song operations.
	FindSongByDirectory(ctx context.Context, libraryID string, directory string) (song *model.Song, err error)
	FindSongByID(ctx context.Context, id string) (song *model.Song, err error)
	FindSongsByLibraryID(ctx context.Context, libraryID string, archived *bool) (songs []*model.Song, err error)

	// Server operations.
	FindServerByID(ctx context.Context, id string) (server *model.Server, err error)
	FindServers(ctx context.Context, filter *model.ServerFilter) (servers []*model.Server, err error)

	// Settings operations.
	FindSetting(ctx context.Context, key string) (value string, err error)

	// Blocklist operations.
	FindBlocklist(ctx context.Context) (entries []*model.BlocklistEntry, err error)

	// Stats.
	FindRecentSongs(ctx context.Context, limit int) (songs []*model.Song, err error)
	FindSongStats(ctx context.Context) (stats *model.DashboardStats, err error)
}

// WriteTX defines all write database operations.
type WriteTX interface {
	ReadTX

	// Library operations.
	CreateLibrary(ctx context.Context, library *model.Library) (err error)
	DeleteLibrary(ctx context.Context, id string) (err error)
	UpdateLibrary(ctx context.Context, library *model.Library) (err error)

	// Song operations.
	CreateSong(ctx context.Context, song *model.Song) (err error)
	DeleteSong(ctx context.Context, id string) (err error)
	DeleteSongsByLibraryID(ctx context.Context, libraryID string) (err error)
	UpdateSong(ctx context.Context, song *model.Song) (err error)

	// Server operations.
	CreateServer(ctx context.Context, server *model.Server) (err error)
	DeleteServer(ctx context.Context, id string) (err error)

	// Settings operations.
	UpdateSetting(ctx context.Context, key string, value string) (err error)

	// Blocklist operations.
	CreateBlocklistEntry(ctx context.Context, entry *model.BlocklistEntry) (err error)
	DeleteBlocklistEntry(ctx context.Context, key string) (err error)
}
