package logic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// Cleanup then reindex must keep the kept copy of an exact duplicate active.
func TestExecuteCleanup(t *testing.T) {
	t.Run("Keeps one duplicate", func(t *testing.T) {
		for range 5 {
			s, lib := newTestService(t)
			ctx := context.Background()
			ini := "[song]\nname = Song #1; live\nartist = Artist\n"

			writeSong(t, filepath.Join(lib.Path, "A"), ini)
			writeSong(t, filepath.Join(lib.Path, "B"), ini)

			if err := s.IndexLibrary(ctx, lib.ID); err != nil {
				t.Fatal(err)
			}

			if err := s.ExecuteCleanup(ctx, []string{lib.ID}, nil); err != nil {
				t.Fatal(err)
			}

			if err := s.IndexLibrary(ctx, lib.ID); err != nil {
				t.Fatal(err)
			}

			live, archived := songCounts(t, s, lib.ID)
			if len(live) != 1 || len(archived) != 1 {
				t.Fatalf("live=%d archived=%d, want 1 and 1", len(live), len(archived))
			}

			if !dirExists(live[0].Directory) || !dirExists(archived[0].Directory) {
				t.Fatalf("resolved dirs missing: live=%s archived=%s", live[0].Directory, archived[0].Directory)
			}

			if !isWithin(lib.ArchivePath, archived[0].Directory) {
				t.Fatalf("archived song %s not under archive root", archived[0].Directory)
			}

			// Archiving only flips a DB flag; the user's song.ini must be byte-for-byte untouched.
			got, err := os.ReadFile(filepath.Join(archived[0].Directory, "song.ini"))
			if err != nil || string(got) != ini {
				t.Fatalf("archived song.ini rewritten: %q (%v)", got, err)
			}
		}
	})

	// A server library's cleanup runs with the requesting client's rules, not the server's stored ones.
	t.Run("Applies given cleanup rules", func(t *testing.T) {
		s, lib := newTestService(t)
		ctx := context.Background()

		writeSong(t, filepath.Join(lib.Path, "A"), "[song]\nname = Song\nartist = Artist\n")

		if err := s.ExecuteCleanup(ctx, []string{lib.ID}, nil); err != nil {
			t.Fatal(err)
		}

		if live, archived := songCounts(t, s, lib.ID); len(live) != 1 || len(archived) != 0 {
			t.Fatalf("own rules: live=%d archived=%d, want 1 and 0", len(live), len(archived))
		}

		rules := s.settings.Load().Cleanup()
		rules.MinRequirements = []model.InstrumentRequirement{{Instrument: "Drums", MinDifficulty: "Expert"}}

		if err := s.ExecuteCleanup(ctx, []string{lib.ID}, rules); err != nil {
			t.Fatal(err)
		}

		if live, archived := songCounts(t, s, lib.ID); len(live) != 0 || len(archived) != 1 {
			t.Fatalf("given rules: live=%d archived=%d, want 0 and 1", len(live), len(archived))
		}

		if len(s.settings.Load().MinRequirements) != 0 {
			t.Fatal("given rules leaked into the stored settings")
		}
	})

	// A full cleanup tidies every library, not only those where something was archived.
	t.Run("Full cleanup deletes videos with nothing to archive", func(t *testing.T) {
		s, lib := newTestService(t)
		ctx := context.Background()
		songDir := filepath.Join(lib.Path, "A")

		writeSong(t, songDir, "[song]\nname = A\nartist = X\n")

		for _, name := range []string{"video.webm", "Video.MP4", "background.mp4", "background.jpg"} {
			if err := os.WriteFile(filepath.Join(songDir, name), []byte("v"), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		if err := s.SetSetting(ctx, settingsKeyDeleteVideo, "true"); err != nil {
			t.Fatal(err)
		}

		if err := s.ExecuteCleanup(ctx, nil, nil); err != nil {
			t.Fatal(err)
		}

		// background.jpg is a still image, not a video.
		entries, err := os.ReadDir(songDir)
		if err != nil || len(entries) != 2 || entries[0].Name() != "background.jpg" || entries[1].Name() != "song.ini" {
			t.Fatalf("song folder holds %v (err %v), want only background.jpg and song.ini", entries, err)
		}
	})

	// Libraries cleaned together find duplicates across each other, not only within each.

	// A library given twice is still cleaned once; scanning it twice would archive every song as a duplicate
	// of itself.
}

func TestIsBetter(t *testing.T) {
	settings := &model.Settings{IconRankings: map[string]int{}, CharterRankings: map[string]int{}}

	tests := []struct {
		name                string
		candidate           model.Song
		current             model.Song
		candidateArchivable bool
		currentArchivable   bool
		expected            bool
	}{
		{name: "read-only candidate vs archivable current", currentArchivable: true, expected: true},
		{name: "archivable candidate vs read-only current", candidateArchivable: true, expected: false},
		{
			name:                "both archivable, candidate better by score",
			candidate:           model.Song{Icon: "best"},
			current:             model.Song{Icon: "good"},
			candidateArchivable: true,
			currentArchivable:   true,
			expected:            true,
		},
		{
			// Requirements tie, so hand-charted difficulties win over a better-ranked generated copy.
			name:      "hand-charted beats generated",
			candidate: model.Song{Icon: "best", Generated: []string{"HardSingle"}, Instruments: map[string][]string{"Single": {"Hard", "Expert"}}},
			current:   model.Song{Icon: "good", Instruments: map[string][]string{"Single": {"Hard", "Expert"}}},
			expected:  false,
		},
		{
			name:      "generated beats a copy lacking the difficulty by score",
			candidate: model.Song{Icon: "best", Generated: []string{"HardSingle"}, Instruments: map[string][]string{"Single": {"Hard", "Expert"}}},
			current:   model.Song{Icon: "good", Instruments: map[string][]string{"Single": {"Expert"}}},
			expected:  true,
		},
		{
			name:      "unranked copies: more difficulties wins",
			candidate: model.Song{Instruments: map[string][]string{"Single": {"Easy", "Medium", "Hard", "Expert"}, "Drums": {"Expert"}}},
			current:   model.Song{Instruments: map[string][]string{"Single": {"Expert"}}},
			expected:  true,
		},
		{
			name:      "generated difficulties don't count",
			candidate: model.Song{Generated: []string{"EasySingle", "MediumSingle", "HardSingle"}, Instruments: map[string][]string{"Single": {"Easy", "Medium", "Hard", "Expert"}}},
			current:   model.Song{Instruments: map[string][]string{"Single": {"Expert"}}},
			expected:  false,
		},
		{
			name:      "ranking beats more difficulties",
			candidate: model.Song{Instruments: map[string][]string{"Single": {"Easy", "Medium", "Hard", "Expert"}}},
			current:   model.Song{Icon: "good", Instruments: map[string][]string{"Single": {"Expert"}}},
			expected:  false,
		},
	}

	settings.IconRankings["best"] = 100
	settings.IconRankings["good"] = 50

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isBetter(settings, &tt.candidate, tt.candidateArchivable, &tt.current, tt.currentArchivable); got != tt.expected {
				t.Errorf("isBetter() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// The preview groups songs as the scan did, so a local song and a server library's copy, judged
// apart, aren't duplicates of each other.
func TestIdentifyByScanGroup(t *testing.T) {
	libMap := map[string]*model.Library{
		"local":  {ID: "local", Name: "Local", Type: model.LibraryLocal},
		"server": {ID: "server", Name: "Server", Type: model.LibraryServer},
	}
	songs := []*model.Song{
		{ID: "a", LibraryID: "local", Artist: "Good Kid", Name: "Wall"},
		{ID: "b", LibraryID: "server", Artist: "Good Kid", Name: "Wall"},
		{ID: "c", LibraryID: "server", Artist: "Good Kid", Name: "Wall"},
	}

	got := identifyByScanGroup(&model.Settings{}, songs, nil, libMap)
	if len(got) != 1 || got[0].LibraryID != "server" {
		t.Fatalf("songs to archive = %+v, want one of the server's two copies", got)
	}
}

func TestIdentifySongsToArchive(t *testing.T) {
	// Only songs that can be archived are listed: a remote library is a read-only copy, so its invalid songs
	// aren't, while a local library's are.
	t.Run("skips remote libraries", func(t *testing.T) {
		libMap := map[string]*model.Library{
			"local":  {ID: "local", Name: "Local", Type: model.LibraryLocal},
			"remote": {ID: "remote", Name: "Remote", Type: model.LibraryRemote},
		}
		invalid := []*model.Song{
			{ID: "a", LibraryID: "local", Name: "Broken Local"},
			{ID: "b", LibraryID: "remote", Name: "Broken Remote"},
		}

		got := identifySongsToArchive(&model.Settings{}, nil, invalid, libMap, cleanedLocally)
		if len(got) != 1 || got[0].ID != "a" {
			t.Fatalf("songs to archive = %+v, want only the local one", got)
		}
	})

	// Songs whose names normalize to nothing share one key, so they aren't duplicates of each other.
	t.Run("skips nameless duplicates", func(t *testing.T) {
		libMap := map[string]*model.Library{"local": {ID: "local", Name: "Local", Type: model.LibraryLocal}}
		songs := []*model.Song{
			{ID: "a", LibraryID: "local", Name: "(?)"},
			{ID: "b", LibraryID: "local"},
		}

		if got := identifySongsToArchive(&model.Settings{}, songs, nil, libMap, cleanedLocally); len(got) != 0 {
			t.Fatalf("songs to archive = %+v, want none", got)
		}
	})

	t.Run("different names that normalize to nothing aren't duplicates", func(t *testing.T) {
		libMap := map[string]*model.Library{"local": {ID: "local", Name: "Local", Type: model.LibraryLocal}}
		songs := []*model.Song{
			{ID: "a", LibraryID: "local", Artist: "Band", Name: "?"},
			{ID: "b", LibraryID: "local", Artist: "Band", Name: "!!!"},
		}

		if got := identifySongsToArchive(&model.Settings{}, songs, nil, libMap, cleanedLocally); len(got) != 0 {
			t.Fatalf("songs to archive = %+v, want none", got)
		}
	})
}

func TestTidySongFiles(t *testing.T) {
	tests := []struct {
		name     string
		settings model.Settings
		// removed and kept list files, relative to the library, that must be gone or still there.
		removed []string
		kept    []string
	}{
		{
			name:     "videos",
			settings: model.Settings{DeleteVideoFiles: true},
			removed:  []string{"Song/video.mp4", "Song/background.mp4", "Song/desktop.ini"},
			kept:     []string{"Song/background.png", "Song/crowd.ogg", "Song/song.ini", "Archive/Song/video.mp4"},
		},
		{
			name:     "crowd",
			settings: model.Settings{DeleteCrowdFiles: true},
			removed:  []string{"Song/crowd.ogg"},
			kept:     []string{"Song/video.mp4", "Song/background.png", "Archive/Song/crowd.ogg"},
		},
		{
			name:     "nothing enabled",
			settings: model.Settings{},
			removed:  []string{"Song/desktop.ini"},
			kept:     []string{"Song/video.mp4", "Song/crowd.ogg", "Archive/Song/video.mp4"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()

			for _, rel := range []string{"Song/video.mp4", "Song/background.mp4", "Song/background.png", "Song/crowd.ogg", "Song/song.ini", "Song/desktop.ini", "Archive/Song/video.mp4", "Archive/Song/crowd.ogg"} {
				path := filepath.Join(root, rel)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			(&Service{}).tidySongFiles(root, filepath.Join(root, "Archive"), &tt.settings)

			for _, rel := range tt.removed {
				if fileExists(filepath.Join(root, rel)) {
					t.Errorf("%s still exists", rel)
				}
			}

			for _, rel := range tt.kept {
				if !fileExists(filepath.Join(root, rel)) {
					t.Errorf("%s was removed", rel)
				}
			}
		})
	}
}

func TestArchiveSong(t *testing.T) {
	tests := []struct {
		name string
		// edit changes the stored row after the scan took its copy.
		edit         func(song *model.Song)
		wantArchived bool
		// wantGenre is what the row must still hold.
		wantGenre string
	}{
		{name: "song allowlisted since the scan stays", edit: func(song *model.Song) { song.Allowlisted = true }, wantGenre: ""},
		{name: "move keeps what changed since the scan", edit: func(song *model.Song) { song.Genre = "Rock" }, wantArchived: true, wantGenre: "Rock"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, lib := newTestService(t)
			ctx := context.Background()

			writeSong(t, filepath.Join(lib.Path, "A"), "[song]\nname = Alpha\nartist = X\n")

			if err := s.IndexLibrary(ctx, lib.ID); err != nil {
				t.Fatal(err)
			}

			live, _ := songCounts(t, s, lib.ID)
			stale, err := s.FindSongByID(ctx, live[0].ID)
			if err != nil {
				t.Fatal(err)
			}

			current := *stale
			tt.edit(&current)

			if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.UpdateSong(ctx, &current) }); err != nil {
				t.Fatal(err)
			}

			moved, err := s.archiveSong(ctx, lib, stale)
			if err != nil {
				t.Fatal(err)
			}

			if moved != tt.wantArchived {
				t.Errorf("archiveSong moved = %v, want %v", moved, tt.wantArchived)
			}

			row, err := s.FindSongByID(ctx, stale.ID)
			if err != nil {
				t.Fatal(err)
			}

			if row.Archived != tt.wantArchived || row.Genre != tt.wantGenre || row.Allowlisted != !tt.wantArchived {
				t.Errorf("row archived=%v genre=%q allowlisted=%v, want archived=%v genre=%q", row.Archived, row.Genre, row.Allowlisted, tt.wantArchived, tt.wantGenre)
			}

			if dirExists(filepath.Join(lib.Path, "A")) == tt.wantArchived {
				t.Errorf("song folder present = %v, want %v", !tt.wantArchived, !tt.wantArchived)
			}
		})
	}
}

func TestScoreSong(t *testing.T) {
	settings := &model.Settings{
		CharterRankings: map[string]int{"harmonix": 5},
		IconRankings:    map[string]int{"bh": 3, "rb3": 2},
	}

	tests := []struct {
		name string
		song model.Song
		want int
	}{
		{name: "icon and charter add", song: model.Song{Icon: "RB3", Charter: "Harmonix"}, want: 7},
		{name: "charter containing a ranked name", song: model.Song{Charter: "Harmonix Official"}, want: 5},
		{name: "icon code inside a charter's name doesn't rank", song: model.Song{Charter: "Abhinav"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := scoreSong(settings, &tt.song); got != tt.want {
				t.Errorf("scoreSong = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCleanupLocal(t *testing.T) {
	t.Run("cancelled cleanup tidies nothing", func(t *testing.T) {
		s, lib := newTestService(t)
		ctx, cancel := context.WithCancel(context.Background())
		video := filepath.Join(lib.Path, "A", "video.mp4")

		writeSong(t, filepath.Join(lib.Path, "A"), "[song]\nname = Alpha\nartist = X\n")

		if err := os.WriteFile(video, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}

		cancel()

		settings := &model.Settings{DeleteVideoFiles: true}

		if err := s.cleanupLocal(ctx, settings, []*model.Library{lib}, []*model.Library{lib}); !errors.Is(err, context.Canceled) {
			t.Fatalf("cleanupLocal = %v, want context.Canceled", err)
		}

		if !fileExists(video) {
			t.Error("a cancelled cleanup still tidied the library")
		}
	})
}

func TestCleanupTargets(t *testing.T) {
	t.Run("across given libraries", func(t *testing.T) {
		ctx := context.Background()
		s, first := newTestService(t)
		second := &model.Library{Name: "Second", Path: filepath.Join(t.TempDir(), "Second"), Type: model.LibraryLocal}
		ini := "[song]\nname = Wall\nartist = Good Kid\n"

		writeSong(t, filepath.Join(first.Path, "Wall"), ini)
		writeSong(t, filepath.Join(second.Path, "Wall"), ini)

		if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, second) }); err != nil {
			t.Fatal(err)
		}

		for _, id := range []string{first.ID, second.ID} {
			if err := s.IndexLibrary(ctx, id); err != nil {
				t.Fatal(err)
			}
		}

		if err := s.ExecuteCleanup(ctx, []string{first.ID, second.ID}, nil); err != nil {
			t.Fatal(err)
		}

		_, firstArchived := songCounts(t, s, first.ID)
		_, secondArchived := songCounts(t, s, second.ID)

		if len(firstArchived)+len(secondArchived) != 1 {
			t.Fatalf("archived %d + %d copies, want exactly one", len(firstArchived), len(secondArchived))
		}
	})

	t.Run("repeated library", func(t *testing.T) {
		ctx := context.Background()
		s, lib := newTestService(t)

		writeSong(t, filepath.Join(lib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		if err := s.ExecuteCleanup(ctx, []string{lib.ID, lib.ID}, nil); err != nil {
			t.Fatal(err)
		}

		if _, archived := songCounts(t, s, lib.ID); len(archived) != 0 {
			t.Fatalf("archived %d songs, want none", len(archived))
		}
	})
}
