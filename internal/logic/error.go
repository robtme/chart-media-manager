package logic

import "errors"

var (
	// errManifestTooLarge means a manifest is over maxManifestSize.
	errManifestTooLarge = errors.New("manifest is larger than 32 MB")
	// errManifestURL means a link is neither a share link nor a public https link to a manifest.
	errManifestURL = errors.New("paste a share link with its ?token=, or a public https link to a manifest")
	// errNoOrigin means the song has no origin link to download from.
	errNoOrigin = errors.New("the library's owner has no download link for this song")
	// errNoSongs means an ingest staged its sources but none held a song.
	errNoSongs = errors.New("no songs found")
	// errOriginPack means the origin link holds more songs than the one shared.
	errOriginPack = errors.New("the download link is a pack of several songs")
	// errOriginRedirect means an origin link redirected off the public internet.
	errOriginRedirect = errors.New("download link redirects to a private or non-https address")
	// errSongAtLibraryRoot is returned for a song whose folder is the library itself, which can't move.
	errSongAtLibraryRoot = errors.New("song folder is the library root")
	// errSourcesUnavailable means no chart source answered a search.
	errSourcesUnavailable = errors.New("no chart source responded")
	// ErrSyncDeleteAll is returned when a sync would delete every local song, unless forced.
	ErrSyncDeleteAll = errors.New("sync would delete all local songs")
	// errUnknownSetting is returned for a key that isn't a setting.
	errUnknownSetting = errors.New("unknown setting")
)
