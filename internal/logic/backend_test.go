package logic

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// songNames returns the songs' names, sorted.
func songNames(songs []*model.Song) []string {
	names := make([]string, 0, len(songs))
	for _, song := range songs {
		names = append(names, song.Name)
	}

	slices.Sort(names)

	return names
}

// importSong imports source into the library and fails t unless it's added as one song.
func importSong(t *testing.T, s *Service, libraryID string, source string) {
	t.Helper()

	if result, err := s.ImportSongsToLibrary(context.Background(), libraryID, []string{source}, nil); err != nil || result.Added != 1 {
		t.Fatalf("ImportSongsToLibrary = %+v, %v, want 1 song", result, err)
	}
}

// Another CMM's shared library is read-only here, and refuses the actions it has no use for.
func TestUnsupportedBackend(t *testing.T) {
	ctx := context.Background()
	s, _ := newTestService(t)
	remote := &model.Library{Name: "Remote", Type: model.LibraryRemote, URL: "http://127.0.0.1:1?token=x"}

	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, remote) }); err != nil {
		t.Fatal(err)
	}

	if err := s.UpdateSong(ctx, remote.ID, &model.Song{ID: "song", Name: "Edited"}); !errors.Is(err, model.ErrLibraryUnsupported) {
		t.Errorf("UpdateSong = %v, want ErrLibraryUnsupported", err)
	}

	if err := s.ExecuteCleanup(ctx, []string{remote.ID}, nil); !errors.Is(err, model.ErrLibraryUnsupported) {
		t.Errorf("ExecuteCleanup = %v, want ErrLibraryUnsupported", err)
	}
}

func TestMergeCatalog(t *testing.T) {
	wall := func() *model.Song { return &model.Song{Artist: "Good Kid", Name: "Wall", Charter: "X"} }
	rift := func() *model.Song { return &model.Song{Artist: "Good Kid", Name: "Rift", Charter: "X"} }

	// Each case's want maps a listed song's name to whether it's downloaded.
	tests := []struct {
		catalog []*model.Song
		local   []*model.Song
		name    string
		want    map[string]bool
	}{
		{name: "empty"},
		{name: "local only", local: []*model.Song{wall()}, want: map[string]bool{"Wall": true}},
		{name: "catalog only", catalog: []*model.Song{wall()}, want: map[string]bool{"Wall": false}},
		{name: "a downloaded catalog song is listed once", local: []*model.Song{wall()}, catalog: []*model.Song{wall(), rift()}, want: map[string]bool{"Wall": true, "Rift": false}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			merged := mergeCatalog(tt.local, tt.catalog)
			if len(merged) != len(tt.want) {
				t.Fatalf("merged %d songs, want %d", len(merged), len(tt.want))
			}

			for _, song := range merged {
				if downloaded, ok := tt.want[song.Name]; !ok || song.Downloaded != downloaded {
					t.Errorf("%s downloaded = %t, want %t (listed: %t)", song.Name, song.Downloaded, downloaded, ok)
				}
			}
		})
	}
}

func TestServerBackendActiveSongs(t *testing.T) {
	ctx := context.Background()
	_, _, client, mirror := newServerPair(t, false)

	server, err := client.findServerByID(ctx, "srv")
	if err != nil {
		t.Fatal(err)
	}

	upstream, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	// The proxy holds the server's listing until released, so a write can land while it's in flight.
	started, release := make(chan struct{}, 1), make(chan struct{})
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-release
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)

	server.URL = front.URL
	if err = client.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		if err := tx.DeleteServer(ctx, server.ID); err != nil {
			return err
		}

		return tx.CreateServer(ctx, server)
	}); err != nil {
		t.Fatal(err)
	}

	b := &serverBackend{s: client, lib: mirror}
	listed := make(chan error, 1)

	go func() {
		_, err := b.activeSongs(ctx)
		listed <- err
	}()

	<-started
	client.forgetServerSongs("srv")
	close(release)

	if err = <-listed; err != nil {
		t.Fatal(err)
	}

	client.serverMu.Lock()
	_, cached := client.serverSongs["srv"][mirror.ID]
	client.serverMu.Unlock()

	if cached {
		t.Fatal("a listing fetched before a write was cached after it")
	}
}

func TestDeleteSong(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()
	ini := "[song]\nname = Alpha\nartist = X\n"

	writeSong(t, filepath.Join(lib.Path, "A"), ini)
	writeSong(t, filepath.Join(lib.Path, "B"), ini)

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	if err := s.ExecuteCleanup(ctx, []string{lib.ID}, nil); err != nil {
		t.Fatal(err)
	}

	_, archived := songCounts(t, s, lib.ID)
	if len(archived) != 1 {
		t.Fatalf("archived = %d, want 1", len(archived))
	}

	if err := s.DeleteSong(ctx, lib.ID, archived[0].ID); err != nil {
		t.Fatal(err)
	}

	if dirExists(archived[0].Directory) {
		t.Fatalf("archived files left behind at %s", archived[0].Directory)
	}
}

// Album art is read from the song directory (album.jpg) and returned as an image data URL; a song
// without art yields an empty string rather than an error.
func TestGetSongAlbumArt(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()

	newSong := func(sub string, withArt bool) string {
		dir := filepath.Join(lib.Path, sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if withArt {
			// Minimal JPEG header bytes so content sniffing yields image/jpeg.
			if err := os.WriteFile(filepath.Join(dir, "album.jpg"), []byte("\xff\xd8\xff\xe0\x00\x10JFIFdummy"), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		id := uuid.NewV7().String()
		if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
			return tx.CreateSong(ctx, &model.Song{ID: id, LibraryID: lib.ID, Directory: sub, RawInstruments: "{}"})
		}); err != nil {
			t.Fatal(err)
		}

		return id
	}

	tests := []struct {
		dir     string
		name    string
		withArt bool
	}{
		{name: "with art", dir: "Artist - Song", withArt: true},
		{name: "without art", dir: "Artist - NoArt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url, err := s.GetSongAlbumArt(ctx, lib.ID, newSong(tt.dir, tt.withArt))
			if err != nil {
				t.Fatalf("GetSongAlbumArt: %v", err)
			}

			if tt.withArt && !strings.HasPrefix(url, "data:image/jpeg;base64,") {
				t.Errorf("GetSongAlbumArt = %q, want an image/jpeg data URL", url)
			}

			if !tt.withArt && url != "" {
				t.Errorf("GetSongAlbumArt = %q, want an empty string", url)
			}
		})
	}
}

func TestImportSongsToLibrary(t *testing.T) {
	// Only the imported song is indexed; the rest of the library is left for its own index.
	t.Run("only the import is indexed", func(t *testing.T) {
		s, lib := newTestService(t)

		writeSong(t, filepath.Join(lib.Path, "Existing"), "[song]\nname = Old\nartist = X\n")

		source := filepath.Join(t.TempDir(), "New")
		writeSong(t, source, "[song]\nname = New\nartist = Y\n")

		importSong(t, s, lib.ID, source)

		songs, _ := songCounts(t, s, lib.ID)
		if len(songs) != 1 || songs[0].Name != "New" || !strings.Contains(songs[0].Directory, model.DownloadFolder) {
			t.Fatalf("indexed %d songs, want only the imported song under %s", len(songs), model.DownloadFolder)
		}
	})

	// Imports drop the video/crowd files cleanup is set to delete, so they never reach the library.
	t.Run("extra files are deleted", func(t *testing.T) {
		s, lib := newTestService(t)

		settings := *s.settings.Load()
		settings.DeleteCrowdFiles = true
		settings.DeleteVideoFiles = true
		s.settings.Store(&settings)

		source := filepath.Join(t.TempDir(), "New")
		writeSong(t, source, "[song]\nname = New\nartist = Y\n")

		for _, name := range []string{"Video.mp4", "crowd.ogg", "song.ogg"} {
			if err := os.WriteFile(filepath.Join(source, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}

		importSong(t, s, lib.ID, source)

		entries, err := os.ReadDir(filepath.Join(lib.Path, model.DownloadFolder, "Y", "New"))
		if err != nil {
			t.Fatal(err)
		}

		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}

		if !slices.Equal(names, []string{"song.ini", "song.ogg"}) {
			t.Fatalf("imported files = %v, want [song.ini song.ogg]", names)
		}
	})

	// Imports are judged as a cleanup would judge them: failing songs and worse duplicates are archived on
	// arrival, with the reason reported.
	t.Run("cleanup rules apply", func(t *testing.T) {
		ctx := context.Background()

		t.Run("failing requirements", func(t *testing.T) {
			s, lib := newTestService(t)
			cleanup := &model.CleanupSettings{MinRequirements: []model.InstrumentRequirement{{Instrument: "Drums", MinDifficulty: "Expert"}}}

			source := filepath.Join(t.TempDir(), "New")
			writeSong(t, source, "[song]\nname = New\nartist = Y\n")

			result, err := s.ImportSongsToLibrary(ctx, lib.ID, []string{source}, cleanup)
			if err != nil || result.Added != 0 || len(result.Archived) != 1 || !strings.Contains(result.Archived[0], "Failed requirements") {
				t.Fatalf("ImportSongsToLibrary = %+v, %v, want the song archived for failing requirements", result, err)
			}

			if songs, archived := songCounts(t, s, lib.ID); len(songs) != 0 || len(archived) != 1 {
				t.Fatalf("%d active, %d archived songs, want the song archived", len(songs), len(archived))
			}
		})

		t.Run("worse duplicate", func(t *testing.T) {
			s, lib := newTestService(t)

			writeSong(t, filepath.Join(lib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\ncharter = Harmonix\n")
			if err := s.IndexLibrary(ctx, lib.ID); err != nil {
				t.Fatal(err)
			}

			source := filepath.Join(t.TempDir(), "Wall")
			writeSong(t, source, "[song]\nname = Wall\nartist = Good Kid\ncharter = Nobody\n")

			result, err := s.ImportSongsToLibrary(ctx, lib.ID, []string{source}, nil)
			if err != nil || result.Added != 0 || len(result.Archived) != 1 || !strings.HasSuffix(result.Archived[0], ": Duplicate") || !slices.Equal(result.ArchivedReasons, []string{"Duplicate"}) {
				t.Fatalf("ImportSongsToLibrary = %+v, %v, want the new copy archived as a duplicate", result, err)
			}

			songs, archived := songCounts(t, s, lib.ID)
			if len(songs) != 1 || songs[0].Charter != "Harmonix" || len(archived) != 1 {
				t.Fatalf("%d active (%+v), %d archived, want only the Harmonix copy active", len(songs), songs, len(archived))
			}
		})
	})

	t.Run("album art is shrunk", func(t *testing.T) {
		s, lib := newTestService(t)

		settings := *s.settings.Load()
		settings.ShrinkAlbumArt = true
		s.settings.Store(&settings)

		source := filepath.Join(t.TempDir(), "New")
		writeSong(t, source, "[song]\nname = New\nartist = Y\n")
		writePNG(t, filepath.Join(source, "album.png"), 4000, 4000, color.RGBA{B: 255, A: 255})

		importSong(t, s, lib.ID, source)

		data, err := os.ReadFile(filepath.Join(lib.Path, model.DownloadFolder, "Y", "New", "album.png"))
		if err != nil {
			t.Fatal(err)
		}

		if config, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || config.Width != maxAlbumArtSide {
			t.Errorf("imported art is %dx%d (%v), want %d wide", config.Width, config.Height, err, maxAlbumArtSide)
		}
	})
}
