package logic

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteAllArchivedSongs(t *testing.T) {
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

	unrelated := filepath.Join(lib.ArchivePath, "keep-me.txt")
	if err := os.WriteFile(unrelated, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteAllArchivedSongs(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated archive file deleted: %v", err)
	}

	live, archived := songCounts(t, s, lib.ID)
	if len(live) != 1 || len(archived) != 0 || !dirExists(live[0].Directory) {
		t.Fatalf("live=%d archived=%d after delete all archived", len(live), len(archived))
	}
}

func TestRestoreAllArchived(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()
	ini := "[song]\nname = Alpha\nartist = X\n"

	writeSong(t, filepath.Join(lib.Path, "Pack", "A"), ini)
	writeSong(t, filepath.Join(lib.Path, "Keep"), ini)

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	if err := s.ExecuteCleanup(ctx, []string{lib.ID}, nil); err != nil {
		t.Fatal(err)
	}

	if err := s.RestoreAllArchived(ctx, lib.ID, nil); err != nil {
		t.Fatal(err)
	}

	live, archived := songCounts(t, s, lib.ID)
	if len(live) != 2 || len(archived) != 0 {
		t.Fatalf("live=%d archived=%d, want 2 and 0", len(live), len(archived))
	}

	for _, song := range live {
		if !isWithin(lib.Path, song.Directory) || strings.Contains(song.Directory, "(") {
			t.Errorf("restored song at %s, want its original folder in the library", song.Directory)
		}
	}
}

func TestArchiveIDSuffix(t *testing.T) {
	tests := []struct {
		name, folder, want string
	}{
		{name: "suffix", folder: "Artist/Song (0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b)", want: "Artist/Song"},
		{name: "numbered folder", folder: "Artist/Song (2)", want: "Artist/Song (2)"},
		{name: "no suffix", folder: "Artist/Song", want: "Artist/Song"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := archiveIDSuffix.ReplaceAllString(tt.folder, ""); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
