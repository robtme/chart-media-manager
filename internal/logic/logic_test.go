package logic

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	cmmhttp "github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/internal/sqlite"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

// isolateHome points the home directory at a temp dir, so nothing a service does under the config dir
// (default archives, the Onyx install) touches the real one.
func isolateHome(t *testing.T) {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

// newTestService returns a service on an in-memory DB plus a library whose archive lives in its own
// temp dir, under an isolated home directory.
func newTestService(t *testing.T) (*Service, *model.Library) {
	t.Helper()

	isolateHome(t)

	db := sqlite.NewDB(":memory:", zerolog.Logger{})
	if err := db.Open(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	s, err := New(zerolog.Logger{}, db, "", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}

	// Keep the caches out of the user's cache dir.
	s.artDir = t.TempDir()
	s.latestPath = filepath.Join(t.TempDir(), "latest-charts.json")
	root := t.TempDir()
	library := &model.Library{
		Name:        "Lib",
		Path:        filepath.Join(root, "Songs"),
		ArchivePath: filepath.Join(root, "Archive"),
		Type:        model.LibraryLocal,
	}

	if err := os.MkdirAll(library.Path, 0o755); err != nil {
		t.Fatal(err)
	}

	// Created through the DB to skip CreateLibrary's background index, which would race the test.
	if err := db.CommitWrite(context.Background(), func(tx domain.WriteTX) error {
		return tx.CreateLibrary(context.Background(), library)
	}); err != nil {
		t.Fatal(err)
	}

	return s, library
}

// newServerPair returns a server-side service and its library, behind an admin API, then a client
// service connected to it as server "srv" and the client's row for that library. With synced set, the
// row has a folder of its own.
func newServerPair(t *testing.T, synced bool) (*Service, *model.Library, *Service, *model.Library) {
	t.Helper()

	const token = "secret"

	ctx := context.Background()
	server, serverLib := newTestService(t)

	srv := httptest.NewServer(cmmhttp.New(zerolog.Nop(), server, token).Handler())
	t.Cleanup(srv.Close)

	client, _ := newTestService(t)
	mirror := &model.Library{Name: "Mirror", Type: model.LibraryServer, ServerID: "srv", ServerLibraryID: serverLib.ID}

	if synced {
		mirror.Path = filepath.Join(t.TempDir(), "Mirror")

		if err := os.MkdirAll(mirror.Path, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := client.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		if err := tx.CreateServer(ctx, &model.Server{ID: "srv", Name: "Server", URL: srv.URL, Token: token}); err != nil {
			return err
		}

		return tx.CreateLibrary(ctx, mirror)
	}); err != nil {
		t.Fatal(err)
	}

	return server, serverLib, client, mirror.WithCapabilities()
}

// takeServerOffline points the client's server connection at an address nothing listens on.
func takeServerOffline(t *testing.T, client *Service) {
	t.Helper()

	ctx := context.Background()

	if err := client.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		if err := tx.DeleteServer(ctx, "srv"); err != nil {
			return err
		}

		return tx.CreateServer(ctx, &model.Server{ID: "srv", Name: "Server", URL: "http://127.0.0.1:1", Token: "secret"})
	}); err != nil {
		t.Fatal(err)
	}
}

// songCounts returns the library's live and archived songs.
func songCounts(t *testing.T, s *Service, libraryID string) ([]*model.Song, []*model.Song) {
	t.Helper()

	songs, err := s.FindSongsByLibraryID(context.Background(), libraryID, nil)
	if err != nil {
		t.Fatal(err)
	}

	var archived, live []*model.Song

	for _, song := range songs {
		if song.Archived {
			archived = append(archived, song)
		} else {
			live = append(live, song)
		}
	}

	return live, archived
}

func writeSong(t *testing.T, dir string, ini string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "song.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeChartSong writes a song folder with a song.ini and a notes.chart.
func writeChartSong(t *testing.T, dir string, ini string, chart string) {
	t.Helper()

	writeSong(t, dir, ini)

	if err := os.WriteFile(filepath.Join(dir, "notes.chart"), []byte(chart), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Reset Database wipes a real (on-disk, scratch) database's libraries and saved settings, and the
// service keeps working on the fresh schema afterwards.
func TestResetDatabase(t *testing.T) {
	// ResetDatabase deletes the default archives under the config dir, which must not be the real one.
	isolateHome(t)

	ctx := context.Background()

	db := sqlite.NewDB(filepath.Join(t.TempDir(), "data.db"), zerolog.Logger{})
	if err := db.Open(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	s, err := New(zerolog.Logger{}, db, "", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}

	library := &model.Library{Name: "Lib", Path: t.TempDir(), ArchivePath: t.TempDir(), Type: model.LibraryLocal}

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, library) }); err != nil {
		t.Fatal(err)
	}

	if err := s.SetSetting(ctx, settingsKeyTheme, "dark"); err != nil {
		t.Fatal(err)
	}

	if err := s.ResetDatabase(); err != nil {
		t.Fatal(err)
	}

	if libraries, err := s.FindLibraries(ctx); err != nil || len(libraries) != 0 {
		t.Fatalf("libraries after reset = %d (err %v), want none", len(libraries), err)
	}

	if settings, err := s.GetSettings(ctx); err != nil || settings.Theme != model.DefaultSettings().Theme {
		t.Fatalf("theme after reset = %q (err %v), want the default", settings.Theme, err)
	}

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateLibrary(ctx, &model.Library{Name: "New", Path: t.TempDir(), Type: model.LibraryLocal})
	}); err != nil {
		t.Fatalf("create a library after reset: %v", err)
	}
}
