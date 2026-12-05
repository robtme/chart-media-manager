package model

import (
	"errors"
	"strings"
)

// LibraryType says where a library's songs come from: a local folder, another CMM's shared library, or
// a library on a connected server, which this CMM administers.
type LibraryType string

const (
	LibraryLocal  LibraryType = "local"
	LibraryRemote LibraryType = "remote"
	LibraryServer LibraryType = "server"
)

// DefaultSharePort is the port libraries are shared on when none is set.
const DefaultSharePort uint16 = 3344

// Library validation errors.
var (
	ErrLibraryArchiveOverlap = errors.New("library: archive path must be outside the library folder")
	ErrLibraryInvalidType    = errors.New("library: type must be local, remote or server")
	ErrLibraryMissingName    = errors.New("library: name is required")
	ErrLibraryMissingPath    = errors.New("library: path is required for a local library")
	ErrLibraryMissingServer  = errors.New("library: a server library needs its server and the library's id there")
	ErrLibraryMissingURL     = errors.New("library: url is required for a remote library")
	// ErrLibraryPathHasSongs is returned for a remote or server library's sync folder that already holds
	// songs: a sync deletes every song its source doesn't list.
	ErrLibraryPathHasSongs = errors.New("library: this folder already contains songs, and a sync deletes those its source doesn't list; choose an empty folder")
	ErrLibraryPathInUse    = errors.New("library: a library already exists at this path")
	// ErrLibraryUnsupported is returned for an action a library's type can't do, such as editing a
	// song in another CMM's shared library.
	ErrLibraryUnsupported = errors.New("library: not supported for this kind of library")
)

// Library is a song folder or a remote source of songs.
type Library struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Path        string      `json:"path"`
	Type        LibraryType `json:"type"`
	URL         string      `json:"url"`
	Token       string      `json:"token"`
	IP          string      `json:"ip"`
	ArchivePath string      `json:"archivePath"`
	// ServerID and ServerLibraryID locate a server library: its connected server, and its id there.
	ServerID        string `json:"serverID,omitempty"`
	ServerLibraryID string `json:"serverLibraryID,omitempty"`
	// ServerLibrary is a server library as its server stores it (path and sharing there), from the last
	// refresh; nil while the server hasn't been reached. Never stored.
	ServerLibrary *Library `json:"serverLibrary,omitempty"`
	// Capabilities is worked out by logic from the type, never stored.
	Capabilities LibraryCapabilities `json:"capabilities"`
	Port         uint16              `json:"port"`
	Shared       bool                `json:"shared"`
}

// Served reports whether this instance serves the library to other CMMs. Only local libraries are
// shared; a server library's sharing is the server's.
func (l *Library) Served() bool {
	return l.Shared && l.Type == LibraryLocal
}

// Validate reports whether the library has the fields required for its type.
func (l *Library) Validate() error {
	if strings.TrimSpace(l.Name) == "" {
		return ErrLibraryMissingName
	}

	switch l.Type {
	case LibraryLocal:
		if strings.TrimSpace(l.Path) == "" {
			return ErrLibraryMissingPath
		}
	case LibraryRemote:
		if strings.TrimSpace(l.URL) == "" {
			return ErrLibraryMissingURL
		}
	case LibraryServer:
		if l.ServerID == "" || l.ServerLibraryID == "" {
			return ErrLibraryMissingServer
		}
	default:
		return ErrLibraryInvalidType
	}

	return nil
}

// WithCapabilities sets the library's capabilities from its type and, for a remote or server library,
// whether it has a sync folder, and returns it.
func (l *Library) WithCapabilities() *Library {
	switch l.Type {
	case LibraryLocal:
		l.Capabilities = LibraryCapabilities{AddSongs: true, Archive: true, Cleanup: true, DeleteSongs: true, EditSongs: true, Organize: true, Share: true}
	case LibraryServer:
		l.Capabilities = LibraryCapabilities{AddSongs: true, Archive: true, Cleanup: true, DeleteSongs: true, Download: l.Path != "", EditSongs: true, Organize: l.Path != "", Sync: true}
	case LibraryRemote:
		l.Capabilities = LibraryCapabilities{Download: l.Path != "", Organize: l.Path != "", Sync: true}
	}

	return l
}

// LibraryCapabilities says what can be done with a library, so callers act on any library alike rather
// than branching on its type.
type LibraryCapabilities struct {
	// AddSongs: songs can be imported, dropped or downloaded into it.
	AddSongs bool `json:"addSongs"`
	// Archive: cleanup archives songs, which can be listed, restored and deleted.
	Archive bool `json:"archive"`
	// Cleanup: it can be indexed, scanned and cleaned up.
	Cleanup bool `json:"cleanup"`
	// DeleteSongs: any of its songs can be deleted. Without it, only a copy downloaded here can.
	DeleteSongs bool `json:"deleteSongs"`
	// Download: its songs can be downloaded, one or all by a sync, into the folder set for it.
	Download bool `json:"download"`
	// EditSongs: song metadata can be edited.
	EditSongs bool `json:"editSongs"`
	// Organize: song folders can be renamed by the organization pattern; for a remote or server library,
	// those in the folder it syncs into.
	Organize bool `json:"organize"`
	// Share: this CMM can share it with others.
	Share bool `json:"share"`
	// Sync: its catalog can be downloaded into a local folder.
	Sync bool `json:"sync"`
}

// LibraryManifest is the catalog a shared library serves, or exports as a file.
type LibraryManifest struct {
	Songs []*Song `json:"songs"`
}

// ManifestImportResult counts what importing a manifest into a library did with its songs. A song the
// manifest lists twice is counted once.
type ManifestImportResult struct {
	// Queued songs were added to the download queue.
	Queued int `json:"queued"`
	// Present songs are already in the library (active or archived) or on the download queue.
	Present int `json:"present"`
	// Blocked songs are on this instance's or a connected server's blocklist.
	Blocked int `json:"blocked"`
	// NoOrigin songs have no download link, so only their owner has them.
	NoOrigin int `json:"noOrigin"`
	// Unmet songs fail the minimum requirements.
	Unmet int `json:"unmet"`
}

// LibraryFilter narrows a library query.
type LibraryFilter struct {
	ID string `json:"-"`
}

// LibrariesResponse is the payload returned by the admin API's library listing.
type LibrariesResponse struct {
	// Onyx reports that the server converts Rock Band packages, so clients upload them unconverted.
	// Older servers omit it, and their clients convert first.
	Onyx      bool       `json:"onyx"`
	Libraries []*Library `json:"libraries"`
}
