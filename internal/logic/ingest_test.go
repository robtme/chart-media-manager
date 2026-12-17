package logic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// A source that fails after writing a song.ini delivers nothing, and is reported as failed.
func TestIngest(t *testing.T) {
	s, lib := newTestService(t)

	broken := ingestSource{name: "broken", stage: func(_ context.Context, dir string) error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}

		if err := os.WriteFile(filepath.Join(dir, "song.ini"), []byte("[song]\nname = A\nartist = B\n"), 0o600); err != nil {
			return err
		}

		return errors.New("download interrupted")
	}}

	result, err := s.ingest(context.Background(), lib, deliverLocal, nil, []ingestSource{broken})
	if err == nil {
		t.Fatal("expected an error")
	}

	if result.Added != 0 || len(result.Failed) != 1 || result.Failed[0] != "broken" {
		t.Errorf("result = %+v, want nothing added and broken failed", result)
	}

	if entries, _ := os.ReadDir(filepath.Join(lib.Path, model.DownloadFolder)); len(entries) != 0 {
		t.Errorf("failed source delivered %d entries", len(entries))
	}

	t.Run("generates difficulties", func(t *testing.T) {
		s, lib := newTestService(t)

		settings := *s.settings.Load()
		settings.GenerateDifficulties = true
		s.settings.Store(&settings)

		source := filepath.Join(t.TempDir(), "Magnetic")
		writeExpertOnlySong(t, source, "Magnetic")

		if result, err := s.ImportSongsToLibrary(context.Background(), lib.ID, []string{source}, nil); err != nil || result.Added != 1 {
			t.Fatalf("ImportSongsToLibrary = %+v, %v; want 1 song", result, err)
		}

		if got := onlySong(t, s, lib.ID); !slices.Equal(got.Generated, allGenerated) {
			t.Errorf("imported song generated %v, want %v", got.Generated, allGenerated)
		}

		if data, err := os.ReadFile(filepath.Join(source, "notes.chart")); err != nil || string(data) != expertOnlyChart {
			t.Errorf("the imported original changed: %q (%v)", data, err)
		}
	})
}

func TestStageSource(t *testing.T) {
	// A server with Onyx gets packages unconverted, but a chart is still prepared, finish included.
	t.Run("raw", func(t *testing.T) {
		s, _ := newTestService(t)
		ctx := context.Background()

		finished := false
		chart := ingestSource{
			stage: func(_ context.Context, dir string) error {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}

				return os.WriteFile(filepath.Join(dir, "notes.chart"), []byte("[Song]\n{\n}\n"), 0o600)
			},
			finish: func(string) error {
				finished = true

				return nil
			},
		}

		if err := s.stageSource(ctx, chart, filepath.Join(t.TempDir(), "chart"), false); err != nil {
			t.Fatal(err)
		}

		if !finished {
			t.Error("a raw upload's chart skipped finish")
		}

		finished = false
		pkg := chart
		pkg.stage = func(_ context.Context, dir string) error {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}

			return os.WriteFile(filepath.Join(dir, "song.con"), []byte("CON "), 0o600)
		}

		if err := s.stageSource(ctx, pkg, filepath.Join(t.TempDir(), "pkg"), false); err != nil {
			t.Fatal(err)
		}

		if finished {
			t.Error("a raw upload's package was prepared here instead of on the server")
		}
	})

	// Only a package Onyx converts here reports converting, then clears it; a chart or a raw upload doesn't.
	t.Run("converting", func(t *testing.T) {
		s, _ := newTestService(t)
		// A missing binary fails the conversion at once, without installing Onyx.
		s.setOnyxStatus(model.OnyxStatus{Path: filepath.Join(t.TempDir(), "onyx")})

		writeFile := func(name string) func(context.Context, string) error {
			return func(_ context.Context, dir string) error {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}

				return os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600)
			}
		}

		tests := []struct {
			name    string
			file    string
			want    []bool
			convert bool
		}{
			{name: "chart", file: "notes.chart", convert: true},
			{name: "raw upload", file: "song.con"},
			{name: "package", file: "song.con", want: []bool{true, false}, convert: true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				var calls []bool

				source := ingestSource{converting: func(active bool) { calls = append(calls, active) }, stage: writeFile(tt.file)}
				_ = s.stageSource(context.Background(), source, filepath.Join(t.TempDir(), "song"), tt.convert)

				if !slices.Equal(calls, tt.want) {
					t.Errorf("converting calls = %v, want %v", calls, tt.want)
				}
			})
		}
	})

	// The owner's copy had nothing generated, so the origin copy must end with none.
	t.Run("origin copy matches an owner without generated sections", func(t *testing.T) {
		s, _ := newTestService(t)
		settings := *s.settings.Load()
		settings.GenerateDifficulties = true
		s.settings.Store(&settings)

		source := s.originSource(&model.Song{Name: "Magnetic", Artist: "Y"}, nil)
		source.stage = func(_ context.Context, dir string) error {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}

			if err := os.WriteFile(filepath.Join(dir, songINI), []byte("[song]\nname = X\nartist = Y\n"), 0o600); err != nil {
				return err
			}

			return os.WriteFile(filepath.Join(dir, "notes.chart"), []byte(expertOnlyChart), 0o600)
		}

		dir := filepath.Join(t.TempDir(), "song")
		if err := s.stageSource(context.Background(), source, dir, true); err != nil {
			t.Fatal(err)
		}

		if got, err := readGenerated(filepath.Join(dir, songINI)); err != nil || len(got) != 0 {
			t.Fatalf("generated = %v, %v; want none", got, err)
		}
	})
}

func TestDeliverSongs(t *testing.T) {
	// A song that can't be moved into the library is named in the result, beside the sources that failed to stage.
	t.Run("move failure", func(t *testing.T) {
		s, lib := newTestService(t)
		root := t.TempDir()

		writeSong(t, filepath.Join(root, "0", "One"), "[song]\nname = One\nartist = Metallica\n")

		// A file where the download folder belongs makes every move fail.
		if err := os.WriteFile(filepath.Join(lib.Path, model.DownloadFolder), nil, 0o600); err != nil {
			t.Fatal(err)
		}

		result, err := s.deliverSongs(context.Background(), s.settings.Load(), lib, root)
		if err == nil || len(result.Failed) != 1 || !strings.HasPrefix(result.Failed[0], "Metallica - One: ") {
			t.Fatalf("result = %+v, err = %v, want the song named as failed", result, err)
		}
	})
}

func TestMoveIntoLibrary(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		song     model.Song
		want     string
	}{
		{
			name: "pattern places the song",
			song: model.Song{Artist: "Metallica", Album: "Ride the Lightning", Name: "Fade to Black"},
			want: filepath.Join(model.DownloadFolder, "Metallica", "Ride the Lightning", "Fade to Black"),
		},
		{
			name:     "a song's folder never holds another song",
			existing: filepath.Join(model.DownloadFolder, "Metallica", "Master of Puppets"),
			song:     model.Song{Artist: "Metallica", Album: "Master of Puppets", Name: "Battery"},
			want:     filepath.Join(model.DownloadFolder, "Metallica - Battery"),
		},
		{
			name: "a song the pattern can't name",
			want: filepath.Join(model.DownloadFolder, archive.SafeName(" - ")),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, lib := newTestService(t)

			if tt.existing != "" {
				dir := filepath.Join(lib.Path, tt.existing)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(filepath.Join(dir, songINI), []byte("[song]\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			songDir := filepath.Join(t.TempDir(), "staged")
			if err := os.MkdirAll(songDir, 0o755); err != nil {
				t.Fatal(err)
			}

			got, err := s.moveIntoLibrary(lib, songDir, &tt.song)
			if err != nil {
				t.Fatal(err)
			}

			if want := filepath.Join(lib.Path, tt.want); got != want {
				t.Errorf("moveIntoLibrary = %s, want %s", got, want)
			}
		})
	}
}

func TestLargestFile(t *testing.T) {
	dir := t.TempDir()

	for name, size := range map[string]int{"readme.txt": 10, "sub/song.pkg": 5000, "sub/art.png": 100} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := largestFile(dir)
	if err != nil {
		t.Fatal(err)
	}

	if filepath.Base(got) != "song.pkg" {
		t.Fatalf("largestFile = %s, want song.pkg", got)
	}
}

func TestArchiveIngested(t *testing.T) {
	remote := &model.Library{ID: "remote", Type: model.LibraryRemote}

	tests := []struct {
		name string
		// existing is written to the library and indexed before the delivery.
		existing string
		// delivered writes the delivered song's folder and returns its song.ini.
		delivered func(t *testing.T, dir string)
		settings  model.Settings
		remote    bool
		// wantArchived is whether the delivered song is archived.
		wantArchived bool
	}{
		{name: "invalid song is archived", delivered: func(t *testing.T, dir string) { writeBrokenSong(t, dir, "Broken") }, wantArchived: true},
		{name: "valid unique song stays", delivered: func(t *testing.T, dir string) { writeSong(t, dir, "[song]\nname = Fine\nartist = Artist\n") }},
		{
			name:     "worse copy of an existing song is archived",
			existing: "[song]\nname = Same\nartist = Artist\ncharter = Good\n",
			delivered: func(t *testing.T, dir string) {
				writeSong(t, dir, "[song]\nname = Same\nartist = Artist\ncharter = Bad\n")
			},
			settings:     model.Settings{CleanupSettings: model.CleanupSettings{CharterRankings: map[string]int{"good": 5}}},
			wantArchived: true,
		},
		{
			name:     "better copy of an existing song stays",
			existing: "[song]\nname = Same\nartist = Artist\ncharter = Bad\n",
			delivered: func(t *testing.T, dir string) {
				writeSong(t, dir, "[song]\nname = Same\nartist = Artist\ncharter = Good\n")
			},
			settings: model.Settings{CleanupSettings: model.CleanupSettings{CharterRankings: map[string]int{"good": 5}}},
		},
		{name: "remote library is never cleaned", remote: true, delivered: func(t *testing.T, dir string) { writeBrokenSong(t, dir, "Remote") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, lib := newTestService(t)
			ctx := context.Background()

			if tt.existing != "" {
				writeSong(t, filepath.Join(lib.Path, "Existing"), tt.existing)
			}

			deliveredDir := filepath.Join(lib.Path, "Downloads", "Delivered")
			tt.delivered(t, deliveredDir)

			if err := s.IndexLibrary(ctx, lib.ID); err != nil {
				t.Fatal(err)
			}

			song := s.processINIFile(filepath.Join(deliveredDir, songINI))

			target := lib
			if tt.remote {
				target = remote
			}

			archived, err := s.archiveIngested(ctx, &tt.settings, target, []*model.Song{song})
			if err != nil {
				t.Fatal(err)
			}

			if got := len(archived) == 1; got != tt.wantArchived {
				t.Fatalf("archived %d songs, want archived=%v", len(archived), tt.wantArchived)
			}

			if dirExists(deliveredDir) == tt.wantArchived {
				t.Errorf("delivered folder present = %v, want %v", !tt.wantArchived, !tt.wantArchived)
			}
		})
	}
}
