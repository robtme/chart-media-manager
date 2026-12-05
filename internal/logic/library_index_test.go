package logic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/internal/sqlite"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

func TestIndexLibrary(t *testing.T) {
	t.Run("song IDs survive a reindex", func(t *testing.T) {
		s, lib := newTestService(t)
		ctx := context.Background()

		writeSong(t, filepath.Join(lib.Path, "A"), "[song]\nname = A\nartist = X\n")

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		before, _ := songCounts(t, s, lib.ID)

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		after, _ := songCounts(t, s, lib.ID)
		if len(before) != 1 || len(after) != 1 || before[0].ID != after[0].ID {
			t.Fatalf("song ID changed across reindex: %v -> %v", before, after)
		}
	})

	// An archive root next to the library ("Songs-Old" beside "Songs") was treated as inside it by a
	// prefix check and never scanned.
	t.Run("sibling archive is scanned", func(t *testing.T) {
		s, lib := newTestService(t)
		ctx := context.Background()

		lib.ArchivePath = lib.Path + "-Old"
		if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.UpdateLibrary(ctx, lib) }); err != nil {
			t.Fatal(err)
		}

		writeSong(t, filepath.Join(lib.Path, "A"), "[song]\nname = A\nartist = X\n")
		writeSong(t, filepath.Join(lib.ArchivePath, "B"), "[song]\nname = B\nartist = X\n")

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		live, archived := songCounts(t, s, lib.ID)
		if len(live) != 1 || len(archived) != 1 {
			t.Fatalf("live=%d archived=%d, want 1 and 1", len(live), len(archived))
		}
	})

	// A folder that can't be read keeps its songs' rows and flags: they'd otherwise be dropped as deleted.
	t.Run("unreadable folder keeps rows", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("permissions aren't enforced here")
		}

		s, lib := newTestService(t)
		ctx := context.Background()

		writeSong(t, filepath.Join(lib.Path, "A"), "[song]\nname = A\nartist = X\n")
		writeSong(t, filepath.Join(lib.Path, "B"), "[song]\nname = B\nartist = X\n")

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
			songs, err := tx.FindSongsByLibraryID(ctx, lib.ID, nil)
			if err != nil {
				return err
			}

			for _, song := range songs {
				if song.Name == "A" {
					song.Allowlisted = true

					return tx.UpdateSong(ctx, song)
				}
			}

			return errors.New("song A not indexed")
		}); err != nil {
			t.Fatal(err)
		}

		locked := filepath.Join(lib.Path, "A")
		if err := os.Chmod(locked, 0o000); err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		live, _ := songCounts(t, s, lib.ID)
		if len(live) != 2 {
			t.Fatalf("indexed %d songs, want both", len(live))
		}

		for _, song := range live {
			if song.Name == "A" && !song.Allowlisted {
				t.Error("song A lost its allowlist flag")
			}
		}
	})
}

// indexSongs must insert just the downloaded song, with parsed metadata and a library-relative
// directory, and re-indexing it must upsert in place (no duplicate row) rather than rebuild the
// whole library.
func TestIndexSongs(t *testing.T) {
	tests := []struct {
		name string
		// root is the download directory passed to indexSongs, songDir where its song.ini sits; both
		// relative to the library.
		root     string
		songDir  string
		artist   string
		songName string
	}{
		{
			name:     "song at the download root",
			root:     filepath.Join("Chart Media Manager", "Metallica - One"),
			songDir:  filepath.Join("Chart Media Manager", "Metallica - One"),
			artist:   "Metallica",
			songName: "One",
		},
		{
			// A pack or oddly-shaped archive can nest the song a level below the download root.
			name:     "song nested below the download root",
			root:     filepath.Join("Chart Media Manager", "Slayer - Raining Blood"),
			songDir:  filepath.Join("Chart Media Manager", "Slayer - Raining Blood", "raining-blood"),
			artist:   "Slayer",
			songName: "Raining Blood",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()

			db := sqlite.NewDB(filepath.Join(t.TempDir(), "test.db"), zerolog.Logger{})
			if err := db.Open(); err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			s, err := New(zerolog.Logger{}, db, "", "1.0.0")
			if err != nil {
				t.Fatal(err)
			}

			ctx := context.Background()

			lib := &model.Library{Name: "Lib", Path: tmpDir, Type: model.LibraryRemote, URL: "http://example.test?token=x"}
			if err := s.CreateLibrary(ctx, lib); err != nil {
				t.Fatal(err)
			}

			writeSong(t, filepath.Join(tmpDir, tt.songDir), "[song]\nartist = "+tt.artist+"\nname = "+tt.songName+"\nicon = gh3")

			// rawSongs reads the stored rows directly (the service layer resolves directories to
			// absolute paths, so read raw to assert library-relative storage).
			rawSongs := func() []*model.Song {
				t.Helper()

				var out []*model.Song
				if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
					songs, err := tx.FindSongsByLibraryID(ctx, lib.ID, nil)
					out = songs

					return err
				}); err != nil {
					t.Fatal(err)
				}

				return out
			}

			root := filepath.Join(tmpDir, tt.root)

			if err := s.indexSongs(ctx, lib.ID, root); err != nil {
				t.Fatalf("indexSongs (insert): %v", err)
			}

			songs := rawSongs()
			if len(songs) != 1 {
				t.Fatalf("song count after insert = %d, want 1", len(songs))
			}

			if got := songs[0]; got.Name != tt.songName || got.Artist != tt.artist {
				t.Errorf("parsed metadata = %q by %q, want %s by %s", got.Name, got.Artist, tt.songName, tt.artist)
			}

			if songs[0].Directory != tt.songDir {
				t.Errorf("stored directory = %q, want library-relative %q", songs[0].Directory, tt.songDir)
			}

			if err := s.indexSongs(ctx, lib.ID, root); err != nil {
				t.Fatalf("indexSongs (re-index): %v", err)
			}

			reindexed := rawSongs()
			if len(reindexed) != 1 {
				t.Fatalf("song count after re-index = %d, want 1 (no duplicate)", len(reindexed))
			}

			if reindexed[0].ID != songs[0].ID {
				t.Errorf("re-index changed the song ID from %s to %s", songs[0].ID, reindexed[0].ID)
			}
		})
	}
}

// Organizing moves folders and rows, so it takes the same lock indexing does.
func TestLockIndex(t *testing.T) {
	s, lib := newTestService(t)

	unlock := s.lockIndex(lib.ID)
	done := make(chan error, 1)

	go func() { done <- s.OrganizeLibrary(context.Background(), lib.ID) }()

	select {
	case <-done:
		t.Fatal("organize ran while the library was being indexed")
	case <-time.After(50 * time.Millisecond):
	}

	unlock()

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A song whose chart can't be read is skipped, but keeps its row, ID and flags.
func TestIndexLibraryUnreadableChart(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions aren't enforced here")
	}

	s, lib := newTestService(t)
	ctx := context.Background()

	dir := filepath.Join(lib.Path, "A")
	writeSong(t, dir, "[song]\nname = A\nartist = X\n")

	chartPath := filepath.Join(dir, "notes.chart")
	if err := os.WriteFile(chartPath, []byte("[ExpertSingle]\n{\n  0 = N 0 0\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	before, _ := songCounts(t, s, lib.ID)
	if len(before) != 1 {
		t.Fatalf("indexed %d songs, want 1", len(before))
	}

	before[0].Allowlisted = true

	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.UpdateSong(ctx, before[0]) }); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(chartPath, 0o000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(chartPath, 0o644) })

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	after, _ := songCounts(t, s, lib.ID)
	if len(after) != 1 || after[0].ID != before[0].ID || !after[0].Allowlisted {
		t.Fatalf("songs after index = %+v, want the original row with its ID and allowlist flag", after)
	}
}
