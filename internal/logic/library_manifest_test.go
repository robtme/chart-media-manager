package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// An export holds only active songs, without this machine's folders.
func TestExportLibraryManifest(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()

	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		if err := tx.CreateSong(ctx, &model.Song{ID: uuid.NewV7().String(), LibraryID: lib.ID, Directory: "Active", Name: "Active", RawInstruments: "{}"}); err != nil {
			return err
		}

		return tx.CreateSong(ctx, &model.Song{ID: uuid.NewV7().String(), LibraryID: lib.ID, Directory: "Gone", Name: "Gone", RawInstruments: "{}", Archived: true})
	}); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := s.ExportLibraryManifest(ctx, lib.ID, path); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var manifest model.LibraryManifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}

	if len(manifest.Songs) != 1 || manifest.Songs[0].Name != "Active" || manifest.Songs[0].Directory != "" {
		t.Fatalf("manifest = %+v, want only Active without its folder", manifest.Songs)
	}
}

// Only songs the library lacks, that meet requirements and have an origin are queued, each once.
func TestImportLibraryManifest(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()

	// Stopped first, so queued jobs stay pending instead of downloading.
	s.cancel()
	s.settings.Store(&model.Settings{MinRequirements: []model.InstrumentRequirement{{Instrument: "Single", MinDifficulty: "Expert"}}})

	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		if err := tx.CreateBlocklistEntry(ctx, &model.BlocklistEntry{Key: model.SongKey("A", "Blocked", ""), Artist: "A", Name: "Blocked", Reason: "broken", CreatedAt: time.Now()}); err != nil {
			return err
		}

		return tx.CreateSong(ctx, &model.Song{ID: uuid.NewV7().String(), LibraryID: lib.ID, Directory: "Have", Artist: "A", Name: "Have", RawInstruments: "{}"})
	}); err != nil {
		t.Fatal(err)
	}

	expert := map[string][]string{"Single": {"Expert"}}
	link := "https://drive.google.com/file/d/x"
	manifest := model.LibraryManifest{Songs: []*model.Song{
		{Artist: "A", Name: "Have", Instruments: expert, DownloadURL: link},
		{Artist: "A", Name: "No Link", Instruments: expert},
		{Artist: "A", Name: "Easy Only", Instruments: map[string][]string{"Single": {"Easy"}}, DownloadURL: link},
		{Artist: "A", Name: "Mirror", Instruments: expert, DownloadSource: model.SourceChorus, DownloadHash: "0123456789abcdef0123456789abcdef"},
		{Artist: "A", Name: "Link", Instruments: expert, DownloadURL: link},
		{Artist: "A", Name: "Link", Instruments: expert, DownloadURL: link},
		{Artist: "A", Name: "Blocked", Instruments: expert, DownloadURL: link},
		// The owner generated Expert; this client doesn't, so its download wouldn't chart it.
		{Artist: "A", Name: "Generated", Instruments: expert, Generated: []string{"ExpertSingle"}, DownloadURL: link},
		nil,
	}}

	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "manifest.json")
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := s.ImportLibraryManifest(ctx, lib.ID, path)
	if err != nil {
		t.Fatal(err)
	}

	if want := (model.ManifestImportResult{Queued: 2, Present: 1, Blocked: 1, NoOrigin: 1, Unmet: 2}); *got != want {
		t.Errorf("import = %+v, want %+v", *got, want)
	}

	queue := s.FindDownloadQueue()
	if len(queue) != 2 || queue[0].Source != model.SourceChorus || queue[1].Result.Listings[0].DownloadURL != link {
		t.Errorf("queue = %+v, want the mirror then the link", queue)
	}

	// Songs already queued aren't queued again.
	if got, err = s.ImportLibraryManifest(ctx, lib.ID, path); err != nil {
		t.Fatal(err)
	}

	if got.Queued != 0 || got.Present != 3 {
		t.Errorf("reimport = %+v, want nothing queued and 3 present", *got)
	}
}

func TestIsManifestURL(t *testing.T) {
	for link, want := range map[string]bool{
		"https://gist.githubusercontent.com/u/x/raw/manifest.json": true,
		"http://192.168.1.10:3344?token=abc":                       false,
		"https://cmm.example.com/prefix?token=abc":                 false,
	} {
		if got := isManifestURL(link); got != want {
			t.Errorf("isManifestURL(%q) = %t, want %t", link, got, want)
		}
	}
}

func TestReadManifest(t *testing.T) {
	tests := []struct {
		wantErr error
		name    string
		body    string
		want    int
	}{
		{name: "songs", body: `{"songs":[{"name":"a"},null,{"name":"b"}]}`, want: 2},
		{name: "too large", body: `{"songs":[` + strings.Repeat(" ", maxManifestSize) + `]}`, wantErr: errManifestTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manifest, err := readManifest(strings.NewReader(tt.body))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if err == nil && len(manifest.Songs) != tt.want {
				t.Fatalf("songs = %d, want %d", len(manifest.Songs), tt.want)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRemoteManifestSongs(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	body, err := json.Marshal(model.LibraryManifest{Songs: []*model.Song{
		{Artist: "A", Name: "Origin", DownloadURL: "https://drive.google.com/file/d/x"},
		{Artist: "A", Name: "Owner Only"},
	}})
	if err != nil {
		t.Fatal(err)
	}

	requests := 0
	transport := manifestHTTP.Transport
	manifestHTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		res := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Etag": {`"v1"`}}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}

		if r.Header.Get("If-None-Match") == `"v1"` {
			res.StatusCode, res.Body = http.StatusNotModified, http.NoBody
		}

		return res, nil
	})
	t.Cleanup(func() { manifestHTTP.Transport = transport })

	// The second fetch revalidates by ETag and reuses the cached catalog.
	lib := &model.Library{ID: "hosted", URL: "https://example.com/manifest.json"}
	for range 2 {
		songs, err := s.remoteManifestSongs(ctx, lib)
		if err != nil {
			t.Fatal(err)
		}

		if len(songs) != 1 || songs[0].Name != "Origin" {
			t.Fatalf("songs = %+v, want only the song with an origin", songs)
		}
	}

	if requests != 2 {
		t.Errorf("requests = %d, want 2", requests)
	}

	if err = s.CheckRemoteLibrary(ctx, "http://192.168.1.5/manifest.json"); !errors.Is(err, errManifestURL) {
		t.Errorf("LAN manifest link = %v, want errManifestURL", err)
	}

	redirect, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://192.168.1.1/", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	if err = manifestHTTP.CheckRedirect(redirect, nil); !errors.Is(err, errManifestURL) {
		t.Errorf("redirect into the LAN = %v, want errManifestURL", err)
	}

	// With no share to fall back to, a failed origin is an error.
	if err = s.originSource(&model.Song{Name: "Dead", DownloadURL: "http://127.0.0.1/x.zip"}, nil).stage(ctx, t.TempDir()); err == nil {
		t.Error("staging a song without a usable origin succeeded")
	}
}

func TestOriginInstruments(t *testing.T) {
	song := &model.Song{
		Generated:   []string{"HardSingle", "MediumSingle", "EasySingle"},
		Instruments: map[string][]string{"Single": {"Expert", "Hard", "Medium", "Easy"}, "Drums": {"Expert"}},
	}

	tests := []struct {
		name      string
		song      *model.Song
		generates bool
		want      map[string][]string
	}{
		{name: "generating here keeps everything", song: song, generates: true, want: song.Instruments},
		{name: "not generating drops the owner's generated difficulties", song: song, want: map[string][]string{"Single": {"Expert"}, "Drums": {"Expert"}}},
		{name: "nothing generated", song: &model.Song{Instruments: song.Instruments}, want: song.Instruments},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := originInstruments(tt.song, tt.generates); !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Errorf("originInstruments = %v, want %v", got, tt.want)
			}
		})
	}
}
