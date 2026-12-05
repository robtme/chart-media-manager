package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// CleanupAdminLibrary cleans up a library on a remote server via its admin API.
func (c *Client) CleanupAdminLibrary(ctx context.Context, libraryID string, cleanup *model.CleanupSettings) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: adminLibraryEndpoint(libraryID) + "/cleanup", payload: cleanup, timeout: transferTimeout}, nil); err != nil {
		return fmt.Errorf("cleanup admin library: %w", err)
	}

	return nil
}

// CreateAdminLibrary creates a library on a remote server via its admin API.
func (c *Client) CreateAdminLibrary(ctx context.Context, library *model.Library) (*model.Library, error) {
	var created model.Library
	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: "admin/libraries", payload: library}, &created); err != nil {
		return nil, fmt.Errorf("create admin library: %w", err)
	}

	return &created, nil
}

// DeleteAdminBlocklistEntry lets a chart the server blocklisted show in searches again.
func (c *Client) DeleteAdminBlocklistEntry(ctx context.Context, key string) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodDelete, endpoint: "admin/blocklist/" + url.PathEscape(key)}, nil); err != nil {
		return fmt.Errorf("delete admin blocklist entry: %w", err)
	}

	return nil
}

// DeleteAdminLibrary deletes a library on a remote server via its admin API.
func (c *Client) DeleteAdminLibrary(ctx context.Context, id string) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodDelete, endpoint: adminLibraryEndpoint(id)}, nil); err != nil {
		return fmt.Errorf("delete admin library: %w", err)
	}

	return nil
}

// DeleteAdminSong deletes a song, active or archived, from a library on a remote server via its admin API.
func (c *Client) DeleteAdminSong(ctx context.Context, libraryID string, songID string) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodDelete, endpoint: adminSongEndpoint(libraryID, songID)}, nil); err != nil {
		return fmt.Errorf("delete admin song: %w", err)
	}

	return nil
}

// DownloadAdminSong writes an active song from a library on a remote server to dst as a tar.zst archive.
func (c *Client) DownloadAdminSong(ctx context.Context, libraryID string, songID string, dst io.Writer) error {
	return c.download(ctx, adminSongEndpoint(libraryID, songID)+"/download", dst)
}

// DownloadSong writes a shared song's archive to dst.
func (c *Client) DownloadSong(ctx context.Context, songID string, dst io.Writer) error {
	return c.download(ctx, "library/download/"+url.PathEscape(songID), dst)
}

// FindAdminBlocklist returns the charts cleanup on the server archived as broken.
func (c *Client) FindAdminBlocklist(ctx context.Context) ([]*model.BlocklistEntry, error) {
	var entries []*model.BlocklistEntry

	if _, err := c.makeRequest(ctx, request{method: http.MethodGet, endpoint: "admin/blocklist"}, &entries); err != nil {
		return nil, fmt.Errorf("find admin blocklist: %w", err)
	}

	return entries, nil
}

// FindAdminLibraries lists the libraries on a remote server via its admin API (server admin token),
// with whether the server converts Rock Band packages.
func (c *Client) FindAdminLibraries(ctx context.Context) (*model.LibrariesResponse, error) {
	var libraries model.LibrariesResponse
	if _, err := c.makeRequest(ctx, request{method: http.MethodGet, endpoint: "admin/libraries"}, &libraries); err != nil {
		return nil, fmt.Errorf("find admin libraries: %w", err)
	}

	return &libraries, nil
}

// FindAdminLibrarySongs lists a library's active or archived songs on a remote server via its admin API.
func (c *Client) FindAdminLibrarySongs(ctx context.Context, libraryID string, archived bool) ([]*model.Song, error) {
	var manifest model.LibraryManifest

	endpoint := fmt.Sprintf("%s/songs?archived=%t", adminLibraryEndpoint(libraryID), archived)
	if _, err := c.makeRequest(ctx, request{method: http.MethodGet, endpoint: endpoint, timeout: transferTimeout}, &manifest); err != nil {
		return nil, fmt.Errorf("find admin library songs: %w", err)
	}

	return manifest.Songs, nil
}

// FindAdminSongArt returns a song's album art (as a data URL) from a remote server via its admin API.
func (c *Client) FindAdminSongArt(ctx context.Context, libraryID string, songID string) (string, error) {
	return c.findSongArt(ctx, adminSongEndpoint(libraryID, songID)+"/art")
}

// FindManifest fetches a shared library's catalog and its ETag. Given the ETag of a copy the caller
// already holds, it returns a nil manifest when the catalog hasn't changed since.
func (c *Client) FindManifest(ctx context.Context, etag string) (*model.LibraryManifest, string, error) {
	header := http.Header{}
	if etag != "" {
		header.Set("If-None-Match", etag)
	}

	var manifest model.LibraryManifest

	res, err := c.makeRequest(ctx, request{method: http.MethodGet, endpoint: "library/manifest", header: header, timeout: transferTimeout}, &manifest)
	if err != nil {
		return nil, "", fmt.Errorf("find library manifest: %w", err)
	}

	if res.status == http.StatusNotModified {
		return nil, etag, nil
	}

	return &manifest, res.header.Get("ETag"), nil
}

// FindSharedSongArt returns a song's album art (as a data URL) from a shared library via its share token.
func (c *Client) FindSharedSongArt(ctx context.Context, songID string) (string, error) {
	return c.findSongArt(ctx, "library/art/"+url.PathEscape(songID))
}

// FindVersion returns the remote server's CMM version.
func (c *Client) FindVersion(ctx context.Context) (string, error) {
	var version struct {
		Version string `json:"version"`
	}

	if _, err := c.makeRequest(ctx, request{method: http.MethodGet, endpoint: "version"}, &version); err != nil {
		return "", fmt.Errorf("find server version: %w", err)
	}

	return version.Version, nil
}

// GenerateAdminSongDifficulties generates a song's missing lower difficulties on a remote server and
// returns the chart sections added.
func (c *Client) GenerateAdminSongDifficulties(ctx context.Context, libraryID string, songID string) ([]string, error) {
	var added []string
	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: adminSongEndpoint(libraryID, songID) + "/difficulties"}, &added); err != nil {
		return nil, fmt.Errorf("generate admin song difficulties: %w", err)
	}

	return added, nil
}

// IndexAdminLibrary indexes a library on a remote server via its admin API.
func (c *Client) IndexAdminLibrary(ctx context.Context, libraryID string) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: adminLibraryEndpoint(libraryID) + "/index", timeout: transferTimeout}, nil); err != nil {
		return fmt.Errorf("index admin library: %w", err)
	}

	return nil
}

// RemoveAdminSongGeneratedDifficulties takes the difficulties generated for a song on a remote server back
// out of its chart.
func (c *Client) RemoveAdminSongGeneratedDifficulties(ctx context.Context, libraryID string, songID string) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodDelete, endpoint: adminSongEndpoint(libraryID, songID) + "/difficulties"}, nil); err != nil {
		return fmt.Errorf("remove admin song generated difficulties: %w", err)
	}

	return nil
}

// RestoreAdminSong restores an archived song on a remote server via its admin API.
func (c *Client) RestoreAdminSong(ctx context.Context, libraryID string, songID string) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: adminSongEndpoint(libraryID, songID) + "/restore", timeout: transferTimeout}, nil); err != nil {
		return fmt.Errorf("restore admin song: %w", err)
	}

	return nil
}

// ScanAdminLibrary scans a library on a remote server via its admin API and returns the results.
func (c *Client) ScanAdminLibrary(ctx context.Context, libraryID string, cleanup *model.CleanupSettings) (*model.ScanResults, error) {
	var results model.ScanResults

	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: adminLibraryEndpoint(libraryID) + "/scan", payload: cleanup, timeout: transferTimeout}, &results); err != nil {
		return nil, fmt.Errorf("scan admin library: %w", err)
	}

	return &results, nil
}

// SetAdminSongAllowlisted sets whether cleanup on the server must never archive a song.
func (c *Client) SetAdminSongAllowlisted(ctx context.Context, libraryID string, songID string, allowlisted bool) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: fmt.Sprintf("%s/allowlist?allowlisted=%t", adminSongEndpoint(libraryID, songID), allowlisted)}, nil); err != nil {
		return fmt.Errorf("set admin song allowlisted: %w", err)
	}

	return nil
}

// UpdateAdminLibrary updates a library on a remote server via its admin API.
func (c *Client) UpdateAdminLibrary(ctx context.Context, library *model.Library) (*model.Library, error) {
	var updated model.Library
	if _, err := c.makeRequest(ctx, request{method: http.MethodPatch, endpoint: adminLibraryEndpoint(library.ID), payload: library, timeout: transferTimeout}, &updated); err != nil {
		return nil, fmt.Errorf("update admin library: %w", err)
	}

	return &updated, nil
}

// UpdateAdminSong saves a song's metadata in a library on a remote server via its admin API.
func (c *Client) UpdateAdminSong(ctx context.Context, libraryID string, song *model.Song) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodPatch, endpoint: adminSongEndpoint(libraryID, song.ID), payload: song}, nil); err != nil {
		return fmt.Errorf("update admin song: %w", err)
	}

	return nil
}

// UploadAdminArchive streams song directories to a library on a remote server as a tar.zst, which the
// server judges by cleanup's rules when given (its own when nil), and returns what was imported.
func (c *Client) UploadAdminArchive(ctx context.Context, libraryID string, dirs []string, cleanup *model.CleanupSettings) (*model.IngestResult, error) {
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)

	// Archived as it's sent, so a large upload is never built in memory.
	go func() {
		writer.CloseWithError(writeUploadForm(form, dirs, cleanup))
	}()

	var result model.IngestResult

	endpoint := adminLibraryEndpoint(libraryID) + "/upload"
	if _, err := c.makeRequest(ctx, request{method: http.MethodPost, endpoint: endpoint, stream: reader, contentType: form.FormDataContentType(), timeout: transferTimeout}, &result); err != nil {
		// Unblocks the writer if the request failed before reading the whole body.
		_ = reader.CloseWithError(err)

		return nil, fmt.Errorf("upload admin archive: %w", err)
	}

	return &result, nil
}

// adminLibraryEndpoint addresses a library, as every admin library route does.
func adminLibraryEndpoint(libraryID string) string {
	return "admin/libraries/" + url.PathEscape(libraryID)
}

// adminSongEndpoint addresses a song by its library, as every admin song route does.
func adminSongEndpoint(libraryID string, songID string) string {
	return adminLibraryEndpoint(libraryID) + "/songs/" + url.PathEscape(songID)
}

// download streams a song archive to dst; it may take far longer than an API call.
func (c *Client) download(ctx context.Context, endpoint string, dst io.Writer) error {
	if _, err := c.makeRequest(ctx, request{method: http.MethodGet, endpoint: endpoint, timeout: transferTimeout, sink: dst}, nil); err != nil {
		return fmt.Errorf("download song: %w", err)
	}

	return nil
}

// findSongArt returns the album art the admin and sharing art routes serve; they differ only in auth.
func (c *Client) findSongArt(ctx context.Context, endpoint string) (string, error) {
	var art struct {
		Art string `json:"art"`
	}

	if _, err := c.makeRequest(ctx, request{method: http.MethodGet, endpoint: endpoint}, &art); err != nil {
		return "", fmt.Errorf("find song art: %w", err)
	}

	return art.Art, nil
}

// writeUploadForm writes the upload route's form: the cleanup rules, then the archive.
func writeUploadForm(form *multipart.Writer, dirs []string, cleanup *model.CleanupSettings) error {
	if cleanup != nil {
		rules, err := json.Marshal(cleanup)
		if err != nil {
			return fmt.Errorf("marshal cleanup rules: %w", err)
		}

		if err = form.WriteField("cleanup", string(rules)); err != nil {
			return fmt.Errorf("write cleanup rules: %w", err)
		}
	}

	part, err := form.CreateFormFile("archive", "songs.tar.zst")
	if err != nil {
		return fmt.Errorf("create archive part: %w", err)
	}

	if err = archive.WriteTarZSTD(part, dirs); err != nil {
		return fmt.Errorf("bundle upload: %w", err)
	}

	return form.Close() //nolint:wrapcheck // Ends the form; the request reports any failure.
}
