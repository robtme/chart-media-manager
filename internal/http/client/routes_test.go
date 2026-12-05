package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	cmmhttp "github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type versionLogic struct{ domain.Logic }

func (*versionLogic) GetVersion() string { return "9.9.9" }

func TestFindManifest(t *testing.T) {
	const etag = `"v1"`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", etag)
		_, _ = w.Write([]byte(`{"songs":[{"id":"s1"}]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "")

	manifest, gotETag, err := c.FindManifest(context.Background(), "")
	if err != nil || manifest == nil || len(manifest.Songs) != 1 || gotETag != etag {
		t.Fatalf("first fetch: manifest %+v, etag %q, err %v", manifest, gotETag, err)
	}

	manifest, gotETag, err = c.FindManifest(context.Background(), etag)
	if err != nil || manifest != nil || gotETag != etag {
		t.Fatalf("unchanged fetch: manifest %+v, etag %q, err %v; want nil manifest", manifest, gotETag, err)
	}
}

// The real server negotiates compression, and a URL typed with a trailing slash must still route.
func TestFindVersion(t *testing.T) {
	logic := &versionLogic{}
	srv := httptest.NewServer(cmmhttp.New(zerolog.Nop(), logic, "").Handler())
	defer srv.Close()

	var gotEncoding string

	inner := http.DefaultTransport
	c := NewClient(srv.URL+"/", "")
	c.client.HTTPClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		res, err := inner.RoundTrip(r)
		if err == nil {
			gotEncoding = res.Header.Get("Content-Encoding")
		}

		return res, err
	})

	version, err := c.FindVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if version != "9.9.9" || gotEncoding != cmmhttp.EncodingTypeZSTD {
		t.Fatalf("version=%q encoding=%q, want 9.9.9 over zstd", version, gotEncoding)
	}
}

type cleanupLogic struct {
	domain.Logic

	got    *model.CleanupSettings
	called bool
}

func (*cleanupLogic) GetVersion() string { return "9.9.9" }

func (l *cleanupLogic) ExecuteCleanup(_ context.Context, _ []string, cleanup *model.CleanupSettings) error {
	l.called = true
	l.got = cleanup

	return nil
}

// A cleanup without a body falls back to the server's own rules.
func TestDeleteAdminSong(t *testing.T) {
	tests := []struct {
		name      string
		libraryID string
		songID    string
		wantPath  string
	}{
		{name: "plain IDs", libraryID: "lib", songID: "song", wantPath: "/admin/libraries/lib/songs/song"},
		{name: "separators are escaped", libraryID: "../x", songID: "a/b", wantPath: "/admin/libraries/..%2Fx/songs/a%2Fb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotPath string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.EscapedPath()

				w.WriteHeader(http.StatusNoContent)
			}))
			defer srv.Close()

			if err := NewClient(srv.URL, "").DeleteAdminSong(context.Background(), tt.libraryID, tt.songID); err != nil {
				t.Fatal(err)
			}

			if gotPath != tt.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tt.wantPath)
			}
		})
	}
}

func TestCleanupAdminLibrary(t *testing.T) {
	const token = "secret"

	logic := &cleanupLogic{}
	srv := httptest.NewServer(cmmhttp.New(zerolog.Nop(), logic, token).Handler())
	defer srv.Close()

	rules := &model.CleanupSettings{
		MinBitrates:     map[string]int{"mp3": 192},
		MinRequirements: []model.InstrumentRequirement{{Instrument: "Drums", MinDifficulty: "Expert"}},
	}

	if err := NewClient(srv.URL, token).CleanupAdminLibrary(context.Background(), "lib-1", rules); err != nil {
		t.Fatalf("CleanupAdminLibrary() error = %v", err)
	}

	if logic.got == nil || logic.got.MinBitrates["mp3"] != 192 || len(logic.got.MinRequirements) != 1 {
		t.Fatalf("server got cleanup rules %+v, want %+v", logic.got, rules)
	}

	logic.called, logic.got = false, rules

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/admin/libraries/lib-1/cleanup", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+token)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if res.StatusCode >= http.StatusBadRequest || !logic.called || logic.got != nil {
		t.Fatalf("body-less cleanup: status %d, called %t, rules %+v; want success with nil rules", res.StatusCode, logic.called, logic.got)
	}
}

type uploadLogic struct {
	domain.Logic

	cleanup *model.CleanupSettings
	files   []string
}

func (*uploadLogic) GetVersion() string { return "9.9.9" }

func (l *uploadLogic) ImportSongsToLibrary(_ context.Context, _ string, paths []string, cleanup *model.CleanupSettings) (*model.IngestResult, error) {
	dest, err := os.MkdirTemp("", "upload-test-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dest)

	if err = archive.ExtractFile(paths[0], dest); err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dest)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		l.files = append(l.files, entry.Name())
	}

	l.cleanup = cleanup

	return &model.IngestResult{Added: len(entries)}, nil
}

// The upload is archived as it streams, so the server must receive the whole song and the rules with it.
func TestUploadAdminArchive(t *testing.T) {
	const token = "secret"

	songDir := filepath.Join(t.TempDir(), "Song")
	if err := os.MkdirAll(songDir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(songDir, "song.ini"), []byte("[song]"), 0o600); err != nil {
		t.Fatal(err)
	}

	logic := &uploadLogic{}
	srv := httptest.NewServer(cmmhttp.New(zerolog.Nop(), logic, token).Handler())
	defer srv.Close()

	rules := &model.CleanupSettings{MinBitrates: map[string]int{"mp3": 192}}

	result, err := NewClient(srv.URL, token).UploadAdminArchive(context.Background(), "lib-1", []string{songDir}, rules)
	if err != nil {
		t.Fatalf("UploadAdminArchive() error = %v", err)
	}

	if result.Added != 1 || !slices.Equal(logic.files, []string{"song.ini"}) {
		t.Fatalf("server extracted %v (added %d), want the song's song.ini", logic.files, result.Added)
	}

	if logic.cleanup == nil || logic.cleanup.MinBitrates["mp3"] != 192 {
		t.Fatalf("server got cleanup rules %+v, want %+v", logic.cleanup, rules)
	}
}

func TestAdminLibraryEndpoint(t *testing.T) {
	tests := []struct{ name, id, want string }{
		{name: "plain", id: "abc", want: "admin/libraries/abc"},
		{name: "escaped", id: "a/b c", want: "admin/libraries/a%2Fb%20c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := adminLibraryEndpoint(tt.id); got != tt.want {
				t.Errorf("adminLibraryEndpoint(%q) = %q, want %q", tt.id, got, tt.want)
			}
		})
	}
}
