package logic

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// A song keeps the date it was first indexed with, even once its folder changes, and the dashboard
// counts and lists it.
func TestGetDashboardStats(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()
	dir := filepath.Join(lib.Path, "A")
	added := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)

	writeSong(t, dir, "[song]\nname = Song\nartist = Artist\n")

	if err := os.Chtimes(dir, added, added); err != nil {
		t.Fatal(err)
	}

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	later := added.Add(48 * time.Hour)
	if err := os.Chtimes(dir, later, later); err != nil {
		t.Fatal(err)
	}

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	stats, err := s.GetDashboardStats(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if stats.TotalSongs != 1 || stats.SongsByLibrary[lib.ID] != 1 || stats.TotalLibraries != 1 {
		t.Fatalf("counts = total %d, library %d, libraries %d; want 1, 1, 1", stats.TotalSongs, stats.SongsByLibrary[lib.ID], stats.TotalLibraries)
	}

	if len(stats.RecentSongs) != 1 || !stats.RecentSongs[0].AddedAt.Equal(added) {
		t.Fatalf("recent songs = %+v, want one added at %v", stats.RecentSongs, added)
	}

	// A server library's songs not yet synced here join the recent songs, filed under the local library;
	// synced ones show once, as the local copy.
	t.Run("server catalog", func(t *testing.T) {
		ctx := context.Background()
		ini := "[song]\nname = Wall\nartist = Good Kid\n"
		server, serverLib, client, mirror := newServerPair(t, true)

		writeSong(t, filepath.Join(serverLib.Path, "Wall"), ini)
		writeSong(t, filepath.Join(serverLib.Path, "Rift"), "[song]\nname = Rift\nartist = Good Kid\n")
		writeSong(t, filepath.Join(mirror.Path, "Wall"), ini)

		if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		if err := client.indexFolder(ctx, mirror.ID); err != nil {
			t.Fatal(err)
		}

		stats, err := client.GetDashboardStats(ctx)
		if err != nil {
			t.Fatal(err)
		}

		got := map[string]bool{}
		for _, song := range stats.RecentSongs {
			if song.LibraryID != mirror.ID {
				t.Errorf("%s filed under library %s, want %s", song.Name, song.LibraryID, mirror.ID)
			}

			got[song.Name] = song.Downloaded
		}

		if len(stats.RecentSongs) != 2 || !got["Wall"] || got["Rift"] {
			t.Fatalf("recent songs = %v (name -> downloaded), want Wall downloaded and Rift not", got)
		}

		// A song added on the server from elsewhere shows on the next load, not only after a restart.
		writeSong(t, filepath.Join(serverLib.Path, "Alchemy"), "[song]\nname = Alchemy\nartist = Good Kid\n")

		if err = server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		if stats, err = client.GetDashboardStats(ctx); err != nil {
			t.Fatal(err)
		}

		if !slices.ContainsFunc(stats.RecentSongs, func(song *model.Song) bool { return song.Name == "Alchemy" }) {
			t.Fatalf("recent songs miss Alchemy, added on the server after the first load")
		}
	})
}
