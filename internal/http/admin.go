package http

import (
	"context"
	"encoding/json"
	"net/http"
	"os"

	"github.com/danielgtaylor/huma/v2"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// adminSecurity gates the server-level admin API behind the server admin token.
var adminSecurity = []map[string][]string{{schemeAdminToken: {}}}

// idRequest addresses a library by its ID.
type idRequest struct {
	ID string `path:"id" doc:"The target id"`
}

// songRequest addresses a song by its library and its own ID.
type songRequest struct {
	ID     string `path:"id" doc:"The song's library ID"`
	SongID string `path:"songID" doc:"The song ID"`
}

// registerAdminRoutes registers the server-level admin API (gated by the server admin token). A
// local CMM connected to this server as an admin manages the server's libraries through these.
func (s *Server) registerAdminRoutes() {
	s.cleanupLibrary()
	s.createLibrary()
	s.deleteBlocklistEntry()
	s.deleteLibrary()
	s.deleteSong()
	s.downloadAdminSong()
	s.findBlocklist()
	s.findLibraries()
	s.findLibrarySongs()
	s.findSongArt()
	s.generateSongDifficulties()
	s.indexLibrary()
	s.removeSongGeneratedDifficulties()
	s.restoreSong()
	s.scanLibrary()
	s.setSongAllowlisted()
	s.updateLibrary()
	s.updateSong()
	s.uploadArchive()
}

func (s *Server) cleanupLibrary() {
	type cleanupLibraryRequest struct {
		Body *model.CleanupSettings `required:"false" doc:"Cleanup rules to use instead of the server's own"`
		ID   string                 `path:"id" doc:"The library ID to clean up"`
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "cleanup-library",
		Summary:     "Clean up (archive failing/duplicate songs in) a library on the server",
		Method:      http.MethodPost,
		Path:        "/admin/libraries/{id}/cleanup",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *cleanupLibraryRequest) (*struct{}, error) {
		if err := s.logic.ExecuteCleanup(ctx, []string{request.ID}, request.Body); err != nil {
			return nil, s.logicError("Failed to clean up library", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) createLibrary() {
	type createLibraryRequest struct {
		Body model.Library
	}

	type createLibraryResponse struct {
		Body model.Library
	}

	huma.Register(s.router, huma.Operation{
		OperationID:   "create-library",
		Summary:       "Create a library on the server",
		Method:        http.MethodPost,
		Path:          "/admin/libraries",
		DefaultStatus: http.StatusCreated,
		Security:      adminSecurity,
	}, func(ctx context.Context, request *createLibraryRequest) (*createLibraryResponse, error) {
		var response createLibraryResponse

		response.Body = request.Body
		// A library on the server is always its own local library with a server-chosen ID, whatever a client sends.
		response.Body.Type = model.LibraryLocal
		response.Body.ID = ""
		response.Body.ServerID, response.Body.ServerLibraryID, response.Body.ServerLibrary = "", "", nil

		if err := s.logic.CreateLibrary(ctx, &response.Body); err != nil {
			return nil, s.logicError("Failed to create library", err)
		}

		return &response, nil
	})
}

func (s *Server) deleteBlocklistEntry() {
	type deleteBlocklistEntryRequest struct {
		Key string `path:"key" doc:"The blocklist entry's key"`
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "delete-blocklist-entry",
		Summary:     "Let a blocklisted chart show in searches again",
		Method:      http.MethodDelete,
		Path:        "/admin/blocklist/{key}",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *deleteBlocklistEntryRequest) (*struct{}, error) {
		if err := s.logic.DeleteBlocklistEntry(ctx, "", request.Key); err != nil {
			return nil, s.logicError("Failed to delete blocklist entry", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) deleteLibrary() {
	huma.Register(s.router, huma.Operation{
		OperationID: "delete-library",
		Summary:     "Delete a library on the server",
		Method:      http.MethodDelete,
		Path:        "/admin/libraries/{id}",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *idRequest) (*struct{}, error) {
		if err := s.logic.DeleteLibrary(ctx, request.ID); err != nil {
			return nil, s.logicError("Failed to delete library", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) deleteSong() {
	huma.Register(s.router, huma.Operation{
		OperationID: "delete-song",
		Summary:     "Delete a song, active or archived, from a library on the server",
		Method:      http.MethodDelete,
		Path:        "/admin/libraries/{id}/songs/{songID}",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *songRequest) (*struct{}, error) {
		if err := s.logic.DeleteSong(ctx, request.ID, request.SongID); err != nil {
			return nil, s.logicError("Failed to delete song", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) downloadAdminSong() {
	huma.Register(s.router, huma.Operation{
		OperationID: "download-admin-song",
		Summary:     "Download an active song from a library on the server as a tar.zst archive",
		Method:      http.MethodGet,
		Path:        "/admin/libraries/{id}/songs/{songID}/download",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *songRequest) (*huma.StreamResponse, error) {
		song, err := s.findSong(ctx, request.ID, request.SongID)
		if err != nil {
			return nil, err
		}

		return s.songArchive(ctx, song)
	})
}

func (s *Server) findBlocklist() {
	type findBlocklistResponse struct {
		Body []*model.BlocklistEntry
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "find-blocklist",
		Summary:     "Find the charts cleanup on the server archived as broken",
		Method:      http.MethodGet,
		Path:        "/admin/blocklist",
		Security:    adminSecurity,
	}, func(ctx context.Context, _ *struct{}) (*findBlocklistResponse, error) {
		entries, err := s.logic.FindBlocklist(ctx)
		if err != nil {
			return nil, s.logicError("Failed to find blocklist", err)
		}

		return &findBlocklistResponse{Body: entries}, nil
	})
}

func (s *Server) findLibraries() {
	type findLibrariesResponse struct {
		Body model.LibrariesResponse
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "find-libraries",
		Summary:     "List all libraries on the server",
		Method:      http.MethodGet,
		Path:        "/admin/libraries",
		Security:    adminSecurity,
	}, func(ctx context.Context, _ *struct{}) (*findLibrariesResponse, error) {
		var response findLibrariesResponse

		var err error
		if response.Body.Libraries, err = s.logic.FindLibraries(ctx); err != nil {
			return nil, s.logicError("Failed to list libraries", err)
		}

		response.Body.Onyx = s.logic.GetOnyxStatus().Path != ""

		return &response, nil
	})
}

func (s *Server) findLibrarySongs() {
	type findLibrarySongsRequest struct {
		ID       string `path:"id" doc:"The library ID"`
		Archived bool   `query:"archived" doc:"List the archived songs instead of the active ones"`
	}

	type findLibrarySongsResponse struct {
		Body model.LibraryManifest
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "find-library-songs",
		Summary:     "List the songs in a library on the server",
		Method:      http.MethodGet,
		Path:        "/admin/libraries/{id}/songs",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *findLibrarySongsRequest) (*findLibrarySongsResponse, error) {
		var response findLibrarySongsResponse

		var err error
		if response.Body.Songs, err = s.logic.FindSongsByLibraryID(ctx, request.ID, &model.SongFilter{Archived: &request.Archived}); err != nil {
			return nil, s.logicError("Failed to list songs", err)
		}

		model.HideSongPaths(response.Body.Songs...)

		return &response, nil
	})
}

func (s *Server) findSongArt() {
	huma.Register(s.router, huma.Operation{
		OperationID: "find-song-art",
		Summary:     "Get a song's album art (data URL) from the server",
		Method:      http.MethodGet,
		Path:        "/admin/libraries/{id}/songs/{songID}/art",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *songRequest) (*songArtResponse, error) {
		return s.songArt(ctx, request.ID, request.SongID)
	})
}

func (s *Server) generateSongDifficulties() {
	type generateSongDifficultiesResponse struct {
		Body []string `doc:"The chart sections added, such as HardSingle"`
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "generate-song-difficulties",
		Summary:     "Generate a song's missing lower difficulties from its Expert notes",
		Method:      http.MethodPost,
		Path:        "/admin/libraries/{id}/songs/{songID}/difficulties",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *songRequest) (*generateSongDifficultiesResponse, error) {
		added, err := s.logic.GenerateSongDifficulties(ctx, request.ID, request.SongID)
		if err != nil {
			return nil, s.logicError("Failed to generate difficulties", err)
		}

		return &generateSongDifficultiesResponse{Body: added}, nil
	})
}

func (s *Server) indexLibrary() {
	huma.Register(s.router, huma.Operation{
		OperationID: "index-library",
		Summary:     "Index a library on the server",
		Method:      http.MethodPost,
		Path:        "/admin/libraries/{id}/index",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *idRequest) (*struct{}, error) {
		if err := s.logic.IndexLibrary(ctx, request.ID); err != nil {
			return nil, s.logicError("Failed to index library", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) removeSongGeneratedDifficulties() {
	huma.Register(s.router, huma.Operation{
		OperationID: "remove-song-generated-difficulties",
		Summary:     "Remove the difficulties generated for a song",
		Method:      http.MethodDelete,
		Path:        "/admin/libraries/{id}/songs/{songID}/difficulties",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *songRequest) (*struct{}, error) {
		if err := s.logic.RemoveSongGeneratedDifficulties(ctx, request.ID, request.SongID); err != nil {
			return nil, s.logicError("Failed to remove generated difficulties", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) restoreSong() {
	huma.Register(s.router, huma.Operation{
		OperationID: "restore-song",
		Summary:     "Restore an archived song to its library on the server",
		Method:      http.MethodPost,
		Path:        "/admin/libraries/{id}/songs/{songID}/restore",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *songRequest) (*struct{}, error) {
		if err := s.logic.RestoreSong(ctx, request.ID, request.SongID); err != nil {
			return nil, s.logicError("Failed to restore song", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) scanLibrary() {
	type scanLibraryRequest struct {
		Body *model.CleanupSettings `required:"false" doc:"Cleanup rules to use instead of the server's own"`
		ID   string                 `path:"id" doc:"The library ID to scan"`
	}

	type scanLibraryResponse struct {
		Body *model.ScanResults
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "scan-library",
		Summary:     "Scan a library on the server for cleanup",
		Method:      http.MethodPost,
		Path:        "/admin/libraries/{id}/scan",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *scanLibraryRequest) (*scanLibraryResponse, error) {
		var response scanLibraryResponse

		var err error
		if response.Body, err = s.logic.ScanLibrary(ctx, []string{request.ID}, request.Body); err != nil {
			return nil, s.logicError("Failed to scan library", err)
		}

		model.HideSongPaths(response.Body.ValidSongs...)
		model.HideSongPaths(response.Body.InvalidSongs...)
		model.HideSongPaths(response.Body.SongsToArchive...)

		return &response, nil
	})
}

func (s *Server) setSongAllowlisted() {
	type setSongAllowlistedRequest struct {
		ID          string `path:"id" doc:"The song's library ID"`
		SongID      string `path:"songID" doc:"The song ID"`
		Allowlisted bool   `query:"allowlisted" doc:"Whether cleanup must never archive the song"`
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "set-song-allowlisted",
		Summary:     "Allowlist a song on the server, or stop allowlisting it",
		Method:      http.MethodPost,
		Path:        "/admin/libraries/{id}/songs/{songID}/allowlist",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *setSongAllowlistedRequest) (*struct{}, error) {
		if err := s.logic.SetSongAllowlisted(ctx, request.ID, request.SongID, request.Allowlisted); err != nil {
			return nil, s.logicError("Failed to update the allowlist", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) updateLibrary() {
	type updateLibraryRequest struct {
		ID   string `path:"id" doc:"The library ID to update"`
		Body model.Library
	}

	type updateLibraryResponse struct {
		Body model.Library
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "update-library",
		Summary:     "Update a library on the server",
		Method:      http.MethodPatch,
		Path:        "/admin/libraries/{id}",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *updateLibraryRequest) (*updateLibraryResponse, error) {
		var response updateLibraryResponse

		response.Body = request.Body
		response.Body.ID = request.ID
		// Server-owned fields never come from a client.
		response.Body.ServerID, response.Body.ServerLibraryID, response.Body.ServerLibrary = "", "", nil

		if err := s.logic.UpdateLibrary(ctx, &response.Body); err != nil {
			return nil, s.logicError("Failed to update library", err)
		}

		// UpdateLibrary keeps the saved sharing, so a client's change to it is applied on its own.
		if request.Body.Shared != response.Body.Shared {
			library, err := s.logic.SetLibraryShared(ctx, request.ID, request.Body.Shared)
			if err != nil {
				return nil, s.logicError("Failed to update library sharing", err)
			}

			response.Body = *library
		}

		return &response, nil
	})
}

func (s *Server) updateSong() {
	type updateSongRequest struct {
		ID     string `path:"id" doc:"The song's library ID"`
		SongID string `path:"songID" doc:"The song ID"`
		Body   model.Song
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "update-song",
		Summary:     "Save a song's metadata in a library on the server",
		Method:      http.MethodPatch,
		Path:        "/admin/libraries/{id}/songs/{songID}",
		Security:    adminSecurity,
	}, func(ctx context.Context, request *updateSongRequest) (*struct{}, error) {
		request.Body.ID = request.SongID

		if err := s.logic.UpdateSong(ctx, request.ID, &request.Body); err != nil {
			return nil, s.logicError("Failed to update song", err)
		}

		return &struct{}{}, nil
	})
}

func (s *Server) uploadArchive() {
	type uploadArchiveForm struct {
		Archive huma.FormFile `form:"archive" required:"true" doc:"The songs as a tar.zst (or any supported) archive"`
		Cleanup string        `form:"cleanup" doc:"The client's cleanup rules (model.CleanupSettings) as JSON; the server's own when empty"`
	}

	type uploadArchiveRequest struct {
		ID      string `path:"id" doc:"The target library ID"`
		RawBody huma.MultipartFormFiles[uploadArchiveForm]
	}

	type uploadArchiveResponse struct {
		Body *model.IngestResult
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "upload-archive",
		Summary:     "Upload a song archive into a library on the server",
		Method:      http.MethodPost,
		Path:        "/admin/libraries/{id}/upload",
		Security:    adminSecurity,
		// Huma defaults bodies to 1 MB read within 5s, which no song archive fits.
		MaxBodyBytes:    maxRequestBody,
		BodyReadTimeout: -1,
	}, func(ctx context.Context, request *uploadArchiveRequest) (*uploadArchiveResponse, error) {
		// net/http only cleans up the original request's form, and chi passes Huma a copy.
		defer request.RawBody.Form.RemoveAll() //nolint:errcheck // Best-effort temp file cleanup.

		form := request.RawBody.Data()
		defer form.Archive.Close()

		var cleanup *model.CleanupSettings
		if form.Cleanup != "" {
			if err := json.Unmarshal([]byte(form.Cleanup), &cleanup); err != nil {
				return nil, huma.Error400BadRequest("Invalid cleanup rules", err)
			}
		}

		// Parts spill to disk (see New), so the archive is imported in place.
		file, ok := form.Archive.File.(*os.File)
		if !ok {
			return nil, huma.Error400BadRequest("Empty archive")
		}

		result, err := s.logic.ImportSongsToLibrary(ctx, request.ID, []string{file.Name()}, cleanup)
		if err != nil {
			return nil, s.logicError("Failed to import upload", err)
		}

		return &uploadArchiveResponse{Body: result}, nil
	})
}
