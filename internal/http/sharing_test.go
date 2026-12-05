package http

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

func cloneSongs(songs []*model.Song) []*model.Song {
	out := make([]*model.Song, len(songs))
	for i, s := range songs {
		c := *s
		out[i] = &c
	}

	return out
}

func newSharingServer() *Server {
	return New(zerolog.Nop(), &mockLogic{
		libraries: []*model.Library{{ID: "lib", Name: "Lib", Type: model.LibraryLocal, Shared: true, Token: "tok"}},
		songs: []*model.Song{
			{ID: "live", LibraryID: "lib", Name: "Live", Directory: "/Users/someone/Songs/Live"},
			{ID: "gone", LibraryID: "lib", Name: "Gone", Directory: "/Users/someone/Archive/Gone", Archived: true},
		},
	}, "")
}

// A quote or semicolon in a song name must not corrupt the Content-Disposition header.
func TestDownloadSong(t *testing.T) {
	libraryPath := t.TempDir()
	if err := os.MkdirAll(filepath.Join(libraryPath, "Song"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(libraryPath, "Song", "song.ini"), []byte("[song]"), 0o600); err != nil {
		t.Fatal(err)
	}

	// A symlink must not abort the stream mid-archive ("write too long").
	if err := os.Symlink(filepath.Join(libraryPath, "Song", "song.ini"), filepath.Join(libraryPath, "Song", "link.ini")); err != nil {
		t.Fatal(err)
	}

	name := `Say "Hi"; Bye`
	server := New(zerolog.Nop(), &mockLogic{
		libraries: []*model.Library{{ID: "lib", Path: libraryPath, Type: model.LibraryLocal, Shared: true, Token: "tok"}},
		songs:     []*model.Song{{ID: "s1", LibraryID: "lib", Name: name, Directory: "Song"}},
	}, "")

	rr := get(server, "/library/download/s1?token=tok")
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d (body=%q)", rr.Code, rr.Body.String())
	}

	_, params, err := mime.ParseMediaType(rr.Header().Get("Content-Disposition"))
	if err != nil || params["filename"] != name+".tar.zst" {
		t.Fatalf("Content-Disposition = %q (err %v), want filename %q", rr.Header().Get("Content-Disposition"), err, name+".tar.zst")
	}

	dest := t.TempDir()
	download := filepath.Join(t.TempDir(), "download")

	if err = os.WriteFile(download, rr.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	if err = archive.ExtractFile(download, dest); err != nil {
		t.Fatalf("extract download: %v", err)
	}

	if _, err = os.Stat(filepath.Join(dest, "song.ini")); err != nil {
		t.Fatalf("song.ini missing from download: %v", err)
	}
}

func TestFindManifest(t *testing.T) {
	server := newSharingServer()

	first := get(server, "/library/manifest?token=tok")
	etag := first.Header().Get("ETag")

	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("status = %d, ETag = %q", first.Code, etag)
	}

	tests := []struct {
		check       func(t *testing.T, rr *httptest.ResponseRecorder)
		name        string
		target      string
		ifNoneMatch string
	}{
		{
			name:   "hides archived songs and host paths",
			target: "/library/manifest?token=tok",
			check: func(t *testing.T, rr *httptest.ResponseRecorder) {
				if rr.Code != http.StatusOK {
					t.Fatalf("status = %d (body=%q)", rr.Code, rr.Body.String())
				}

				var manifest model.LibraryManifest
				if err := json.NewDecoder(rr.Body).Decode(&manifest); err != nil {
					t.Fatal(err)
				}

				if len(manifest.Songs) != 1 || manifest.Songs[0].Directory != "" {
					t.Fatalf("manifest leaked archived songs or host paths: %+v", manifest.Songs)
				}
			},
		},
		{
			name:   "unknown query parameter rejected",
			target: "/library/manifest?token=tok&bogus=1",
			check: func(t *testing.T, rr *httptest.ResponseRecorder) {
				if rr.Code < http.StatusBadRequest {
					t.Fatalf("unknown param accepted: status = %d", rr.Code)
				}
			},
		},
		{
			name:        "unchanged manifest",
			target:      "/library/manifest?token=tok",
			ifNoneMatch: etag,
			check: func(t *testing.T, rr *httptest.ResponseRecorder) {
				if rr.Code != http.StatusNotModified || rr.Body.Len() != 0 {
					t.Fatalf("unchanged manifest: status = %d, body = %q, want an empty 304", rr.Code, rr.Body.String())
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.target, http.NoBody)
			req.Header.Set("Accept", "application/json")

			if tt.ifNoneMatch != "" {
				req.Header.Set("If-None-Match", tt.ifNoneMatch)
			}

			rr := httptest.NewRecorder()
			server.Handler().ServeHTTP(rr, req)

			tt.check(t, rr)
		})
	}
}

func TestFindSharedSongArt(t *testing.T) {
	server := newSharingServer()

	tests := []struct {
		name       string
		songID     string
		wantStatus int
	}{
		{name: "archived song is not shared", songID: "gone", wantStatus: http.StatusBadRequest},
		{name: "live song", songID: "live", wantStatus: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rr := get(server, "/library/art/"+tt.songID+"?token=tok"); rr.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body=%q)", rr.Code, tt.wantStatus, rr.Body.String())
			}
		})
	}
}

// TestManifestFingerprint verifies the manifest version fingerprint is stable for an unchanged
// catalog and changes when any identifying/displayed field (or the song set) changes, so clients
// correctly reuse or refetch the manifest.
func TestManifestFingerprint(t *testing.T) {
	base := []*model.Song{
		{ID: "1", Artist: "Metallica", Name: "One", Album: "...And Justice", Charter: "harmonix", Icon: "gh3", Instruments: map[string][]string{"Single": {"Expert"}}},
		{ID: "2", Artist: "Slayer", Name: "Raining Blood", Charter: "neversoft", Icon: "gh3", Instruments: map[string][]string{"Single": {"Hard", "Expert"}}},
	}

	tests := []struct {
		mutate     func([]*model.Song) []*model.Song
		name       string
		wantChange bool
	}{
		{name: "identical catalog", mutate: cloneSongs},
		{
			name: "metadata change",
			mutate: func(s []*model.Song) []*model.Song {
				c := cloneSongs(s)
				c[0].Name = "Two"
				return c
			},
			wantChange: true,
		},
		{
			name: "instrument/difficulty change",
			mutate: func(s []*model.Song) []*model.Song {
				c := cloneSongs(s)
				c[0].Instruments = map[string][]string{"Single": {"Medium", "Expert"}}
				return c
			},
			wantChange: true,
		},
		{
			name: "added date change",
			mutate: func(s []*model.Song) []*model.Song {
				c := cloneSongs(s)
				c[0].AddedAt = time.Unix(1, 0)
				return c
			},
			wantChange: true,
		},
		{
			name: "song removed",
			mutate: func(s []*model.Song) []*model.Song {
				return cloneSongs(s)[:1]
			},
			wantChange: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if changed := manifestFingerprint(base) != manifestFingerprint(tt.mutate(base)); changed != tt.wantChange {
				t.Errorf("fingerprint changed = %v, want %v", changed, tt.wantChange)
			}
		})
	}
}
