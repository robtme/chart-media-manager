package http

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// librarySecurity gates the sharing routes behind a library's share token.
var librarySecurity = []map[string][]string{{schemeLibraryToken: {}}}

// ShareTokenRequest declares the ?token= share URLs carry, which the auth middleware reads; strict
// query validation would otherwise reject it. It's exported only because Huma skips unexported
// embedded structs.
type ShareTokenRequest struct {
	Token string `query:"token" doc:"Library share token, for clients that can't send the bearer header (share URLs)."`
}

// sharedSongRequest addresses a song in the shared library.
type sharedSongRequest struct {
	ShareTokenRequest

	ID string `path:"id" doc:"The song ID"`
}

// songArtResponse carries a song's album art as a data URL.
type songArtResponse struct {
	Body struct {
		Art string `json:"art"`
	}
}

// registerSharingRoutes registers the per-library sharing endpoints (gated by a library share token).
func (s *Server) registerSharingRoutes() {
	s.downloadSong()
	s.findManifest()
	s.findSharedSongArt()
}

func (s *Server) downloadSong() {
	huma.Register(s.router, huma.Operation{
		OperationID: "download-song",
		Summary:     "Download a song as a tar.zst archive",
		Method:      http.MethodGet,
		Path:        "/library/download/{id}",
		Security:    librarySecurity,
	}, func(ctx context.Context, request *sharedSongRequest) (*huma.StreamResponse, error) {
		song, err := s.findSharedSong(ctx, request.ID)
		if err != nil {
			return nil, err
		}

		return s.songArchive(ctx, song)
	})
}

// findManifest serves the shared library's catalog, with a fingerprint of it as the ETag so a client
// holding an unchanged copy gets a 304 instead of the (potentially multi-MB) body.
func (s *Server) findManifest() {
	type findManifestRequest struct {
		ShareTokenRequest

		IfNoneMatch string `header:"If-None-Match" doc:"The ETag of the manifest the client already has."`
	}

	type findManifestResponse struct {
		ETag string `header:"ETag"`
		Body model.LibraryManifest
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "find-manifest",
		Summary:     "List the songs in the shared library",
		Method:      http.MethodGet,
		Path:        "/library/manifest",
		Security:    librarySecurity,
	}, func(ctx context.Context, request *findManifestRequest) (*findManifestResponse, error) {
		var response findManifestResponse

		var err error
		if response.Body.Songs, err = s.sharedSongs(ctx); err != nil {
			return nil, err
		}

		response.ETag = strconv.Quote(manifestFingerprint(response.Body.Songs))
		if request.IfNoneMatch == response.ETag {
			return nil, huma.Status304NotModified()
		}

		return &response, nil
	})
}

// findSharedSong returns a song only if it belongs to the token's library and is served by it.
func (s *Server) findSharedSong(ctx context.Context, songID string) (*model.Song, error) {
	libraryID, _ := ctx.Value(libraryIDContextKey).(string)

	return s.findSong(ctx, libraryID, songID)
}

// findSharedSongArt serves a shared song's album art so a client browsing the catalog can show art
// for songs it hasn't downloaded yet, without pulling the whole song archive.
func (s *Server) findSharedSongArt() {
	huma.Register(s.router, huma.Operation{
		OperationID: "find-shared-song-art",
		Summary:     "Get a shared song's album art (data URL)",
		Method:      http.MethodGet,
		Path:        "/library/art/{id}",
		Security:    librarySecurity,
	}, func(ctx context.Context, request *sharedSongRequest) (*songArtResponse, error) {
		song, err := s.findSharedSong(ctx, request.ID)
		if err != nil {
			return nil, err
		}

		return s.songArt(ctx, song.LibraryID, song.ID)
	})
}

// findSong returns an active song of the library. Archived songs are hidden from the manifest and their
// folder isn't under the library path, so they aren't downloadable either.
func (s *Server) findSong(ctx context.Context, libraryID string, songID string) (*model.Song, error) {
	song, err := s.logic.FindSongByID(ctx, songID)
	if err != nil {
		return nil, s.logicError("Failed to find song", err)
	}

	if song.LibraryID != libraryID || song.Archived {
		return nil, huma.Error400BadRequest(NotFoundDetail)
	}

	return song, nil
}

// manifestFingerprint hashes the songs as served, so editing any field a client sees changes the ETag.
func manifestFingerprint(songs []*model.Song) string {
	h := fnv.New64a()

	// Writes to a hash never fail, and a Song always encodes.
	_ = json.NewEncoder(h).Encode(songs)

	return strconv.FormatUint(h.Sum64(), 16)
}

// sharedSongs returns the token's library's active songs as served to clients, without directories.
func (s *Server) sharedSongs(ctx context.Context) ([]*model.Song, error) {
	libraryID, _ := ctx.Value(libraryIDContextKey).(string)

	songs, err := s.logic.FindSongsByLibraryID(ctx, libraryID, &model.SongFilter{Archived: new(false)})
	if err != nil {
		return nil, s.logicError("Failed to list songs", err)
	}

	model.HideSongPaths(songs...)

	return songs, nil
}

// songArchive streams an active song as a tar.zst archive; the admin and sharing routes differ only in
// how they authorize.
func (s *Server) songArchive(ctx context.Context, song *model.Song) (*huma.StreamResponse, error) {
	library, err := s.logic.FindLibraryByID(ctx, song.LibraryID)
	if err != nil {
		return nil, s.logicError("Failed to resolve library", err)
	}

	return &huma.StreamResponse{
		Body: func(hctx huma.Context) {
			hctx.SetHeader("Content-Type", "application/zstd")
			hctx.SetHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": song.Name + ".tar.zst"}))

			// Stored under the song folder's name; extraction lifts a lone top-level folder.
			root := filepath.Join(library.Path, song.Directory)
			if writeErr := archive.WriteTarZSTD(hctx.BodyWriter(), []string{root}); writeErr != nil {
				s.logger.Error().Err(writeErr).Str("songID", song.ID).Msg("Failed to stream song archive")

				// Aborts the response so the client sees a failed transfer, not a truncated archive that looks complete.
				panic(http.ErrAbortHandler)
			}
		},
	}, nil
}

// songArt returns a song's album art; the admin and sharing routes differ only in how they authorize.
func (s *Server) songArt(ctx context.Context, libraryID string, songID string) (*songArtResponse, error) {
	var response songArtResponse

	var err error
	if response.Body.Art, err = s.logic.GetSongAlbumArt(ctx, libraryID, songID); err != nil {
		return nil, s.logicError("Failed to get song art", err)
	}

	return &response, nil
}
