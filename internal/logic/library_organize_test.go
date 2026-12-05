package logic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

func countSongINIs(t *testing.T, root string) int {
	t.Helper()

	count := 0

	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "song.ini" {
			count++
		}

		return nil
	})

	return count
}

func TestFormatFolderName(t *testing.T) {
	tests := []struct {
		song    model.Song
		name    string
		pattern string
		want    string
	}{
		{
			name:    "pattern subdirectories",
			pattern: "{source}/{artist} - {name}",
			song:    model.Song{Artist: "Eminem", Name: "Berzerk", Icon: "gh5"},
			want:    filepath.Join("Guitar Hero 5", "Eminem - Berzerk"),
		},
		{
			name:    "metadata stays in one segment",
			pattern: "{artist}/{name}",
			song:    model.Song{Artist: "AC/DC", Name: "T.N.T."},
			want:    filepath.Join("ACDC", "T.N.T"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatFolderName(tt.pattern, &tt.song); got != tt.want {
				t.Errorf("formatFolderName = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOrganizeLibrary(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		ini  string
		// wantINI is where the song.ini should land, relative to the library; "" skips the check.
		wantINI string
		// blocked puts a file where the artist folder belongs, so the move fails and must be reported.
		blocked bool
	}{
		{
			// The default pattern can target a folder inside the song's own, which mustn't recurse forever.
			name:    "into a folder inside its own",
			dir:     model.DownloadFolder,
			ini:     "[song]\nname = One\nartist = Metallica\nalbum = zzz\n",
			wantINI: filepath.Join(model.DownloadFolder, "Metallica", "zzz", "One", "song.ini"),
		},
		{
			// Only a numbered " (n)" marks a folder as the same-named song's neighbour.
			name:    "a parenthesised name that isn't a number",
			dir:     filepath.Join(model.DownloadFolder, "Metallica", "zzz", "One (Live)"),
			ini:     "[song]\nname = One\nartist = Metallica\nalbum = zzz\n",
			wantINI: filepath.Join(model.DownloadFolder, "Metallica", "zzz", "One", "song.ini"),
		},
		{
			name:    "a failed move",
			dir:     "Song",
			ini:     "[song]\nname = One\nartist = Metallica\nalbum = zzz\n",
			blocked: true,
		},
		{
			name: "metadata cannot lead out of the library",
			dir:  "Song",
			ini:  "[song]\nname = Name\nartist = ..\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, lib := newTestService(t)
			ctx := context.Background()

			writeSong(t, filepath.Join(lib.Path, tt.dir), tt.ini)

			if err := s.IndexLibrary(ctx, lib.ID); err != nil {
				t.Fatal(err)
			}

			if tt.blocked {
				if err := os.WriteFile(filepath.Join(lib.Path, model.DownloadFolder), []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			if err := s.OrganizeLibrary(ctx, lib.ID); (err != nil) != tt.blocked {
				t.Fatalf("OrganizeLibrary() = %v, want an error: %t", err, tt.blocked)
			}

			if tt.wantINI != "" {
				if _, err := os.Stat(filepath.Join(lib.Path, tt.wantINI)); err != nil {
					t.Fatalf("song not organized: %v", err)
				}
			}

			if n := countSongINIs(t, lib.Path); n != 1 {
				t.Fatalf("found %d song.ini files in the library after organize, want 1", n)
			}
		})
	}

	// An unsynced server library has no folder; organizing it must refuse rather than tidy the working
	// directory.
	t.Run("library without a folder", func(t *testing.T) {
		s, _ := newTestService(t)
		ctx := context.Background()
		mirror := &model.Library{Name: "Mirror", Type: model.LibraryServer, ServerID: "server", ServerLibraryID: "lib"}

		if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, mirror) }); err != nil {
			t.Fatal(err)
		}

		cwd := t.TempDir()
		empty := filepath.Join(cwd, "empty")

		if err := os.Mkdir(empty, 0o755); err != nil {
			t.Fatal(err)
		}

		t.Chdir(cwd)

		if err := s.OrganizeLibrary(ctx, mirror.ID); !errors.Is(err, model.ErrLibraryUnsupported) {
			t.Fatalf("err = %v, want ErrLibraryUnsupported", err)
		}

		if _, err := os.Stat(empty); err != nil {
			t.Fatalf("empty folder in the working directory was removed: %v", err)
		}
	})

	// A server library's synced folder can be organized, and organizing survives later syncs: sync matches
	// songs by metadata, not folder. With organizeAutomatically on, a sync organizes what it downloads.
	t.Run("synced library", func(t *testing.T) {
		ctx := context.Background()
		server, serverLib, client, mirror := newServerPair(t, true)

		writeSong(t, filepath.Join(serverLib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")

		if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		if err := client.SyncLibrary(ctx, mirror.ID, false, nil); err != nil {
			t.Fatal(err)
		}

		settings := *client.settings.Load()
		settings.FolderOrganizationPattern = model.DownloadFolder + "/{artist}/{name}"
		client.settings.Store(&settings)

		if err := client.OrganizeLibrary(ctx, mirror.ID); err != nil {
			t.Fatal(err)
		}

		wall := filepath.Join(mirror.Path, model.DownloadFolder, "Good Kid", "Wall", "song.ini")
		if _, err := os.Stat(wall); err != nil {
			t.Fatalf("organized song missing: %v", err)
		}

		writeSong(t, filepath.Join(serverLib.Path, "Rift"), "[song]\nname = Rift\nartist = Good Kid\n")

		if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		settings.OrganizeAutomatically = true
		client.settings.Store(&settings)

		var downloaded []string

		if err := client.SyncLibrary(ctx, mirror.ID, false, func(_ int, _ int, song string) { downloaded = append(downloaded, song) }); err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(downloaded, []string{"Rift"}) {
			t.Errorf("sync downloaded %v, want only Rift: the organized Wall still matches", downloaded)
		}

		for _, song := range []string{"Wall", "Rift"} {
			if _, err := os.Stat(filepath.Join(mirror.Path, model.DownloadFolder, "Good Kid", song, "song.ini")); err != nil {
				t.Errorf("%s isn't organized: %v", song, err)
			}
		}
	})

	// Two songs with one name share a folder pattern: the second sits at "<name> (1)", and organizing again
	// leaves both where they are instead of swapping them.
	t.Run("numbered folder", func(t *testing.T) {
		s, lib := newTestService(t)
		ctx := context.Background()
		ini := "[song]\nname = One\nartist = Metallica\n"

		writeSong(t, filepath.Join(lib.Path, "first"), ini)
		writeSong(t, filepath.Join(lib.Path, "second"), ini)

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		if err := s.OrganizeLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		dirs := func() []string {
			songs, err := s.songRows(ctx, lib.ID, nil)
			if err != nil {
				t.Fatal(err)
			}

			var dirs []string
			for _, song := range songs {
				dirs = append(dirs, song.ID+" "+song.Directory)
			}

			slices.Sort(dirs)

			return dirs
		}

		first := dirs()

		if err := s.OrganizeLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		if second := dirs(); !slices.Equal(first, second) {
			t.Fatalf("second organize moved songs: %v -> %v", first, second)
		}
	})
}
