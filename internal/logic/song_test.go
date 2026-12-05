package logic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestUpdateSongINI(t *testing.T) {
	t.Run("rewrites metadata fields", func(t *testing.T) {
		iniContent := `
[song]
artist = Old Artist
name = Old Name
album = Old Album
`
		iniPath := filepath.Join(t.TempDir(), "song.ini")
		if err := os.WriteFile(iniPath, []byte(iniContent), 0o644); err != nil {
			t.Fatalf("write song.ini: %v", err)
		}

		s := &Service{}
		updatedSong := &model.Song{
			Artist: "New Artist",
			Name:   "New Name",
			Album:  "New Album",
			Genre:  "New Genre",
			Year:   "2023",
			Icon:   "new_icon",
		}

		if err := updateSongINI(iniPath, updatedSong); err != nil {
			t.Fatalf("update song.ini: %v", err)
		}

		processedSong := s.processINIFile(iniPath)
		if processedSong.Artist != "New Artist" {
			t.Errorf("expected artist 'New Artist', got '%s'", processedSong.Artist)
		}

		if processedSong.Name != "New Name" {
			t.Errorf("expected name 'New Name', got '%s'", processedSong.Name)
		}

		if processedSong.Album != "New Album" {
			t.Errorf("expected album 'New Album', got '%s'", processedSong.Album)
		}

		if processedSong.Genre != "New Genre" {
			t.Errorf("expected genre 'New Genre', got '%s'", processedSong.Genre)
		}

		if processedSong.Year != "2023" {
			t.Errorf("expected year '2023', got '%s'", processedSong.Year)
		}

		if processedSong.Icon != "new_icon" {
			t.Errorf("expected icon 'new_icon', got '%s'", processedSong.Icon)
		}
	})

	t.Run("overwrites capitalized keys", func(t *testing.T) {
		iniPath := filepath.Join(t.TempDir(), "song.ini")
		if err := os.WriteFile(iniPath, []byte("[song]\nName = Old\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := updateSongINI(iniPath, &model.Song{Name: "New"}); err != nil {
			t.Fatal(err)
		}

		if got := (&Service{}).processINIFile(iniPath); got.Name != "New" {
			t.Errorf("name = %q, want the edit to replace the existing Name key", got.Name)
		}
	})

	t.Run("keeps values with comment characters", func(t *testing.T) {
		iniPath := filepath.Join(t.TempDir(), "song.ini")
		if err := os.WriteFile(iniPath, []byte("[Song]\nloading_phrase = Best song #1 ever; really\nname = Old\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		song := &model.Song{Name: "Track #9", Artist: "AC/DC; live"}
		if err := updateSongINI(iniPath, song); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(iniPath)
		if err != nil {
			t.Fatal(err)
		}

		for _, want := range []string{"loading_phrase = Best song #1 ever; really", "name           = Track #9", "artist         = AC/DC; live"} {
			if !strings.Contains(string(got), want) {
				t.Errorf("song.ini missing %q:\n%s", want, got)
			}
		}

		if strings.Contains(string(got), "`") || strings.Contains(string(got), "album") || strings.Count(string(got), "[") != 1 {
			t.Errorf("song.ini mangled:\n%s", got)
		}
	})
}

func TestRemoveSongDir(t *testing.T) {
	tests := []struct {
		// dir is the folder to remove, relative to the test's root.
		name    string
		dir     string
		wantErr bool
	}{
		{name: "song inside the library", dir: filepath.Join("Songs", "A")},
		{name: "song inside the archive", dir: filepath.Join("Archive", "A (id)")},
		{name: "library root", dir: "Songs", wantErr: true},
		{name: "archive root", dir: "Archive", wantErr: true},
		{name: "outside both", dir: "Elsewhere", wantErr: true},
		{name: "traversal out of the library", dir: filepath.Join("Songs", "..", "Elsewhere"), wantErr: true},
		{name: "sibling sharing the library's prefix", dir: "Songs-Old", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			library := &model.Library{Path: filepath.Join(root, "Songs"), ArchivePath: filepath.Join(root, "Archive")}

			for _, dir := range []string{"Songs/A", "Archive/A (id)", "Elsewhere", "Songs-Old"} {
				writeSong(t, filepath.Join(root, dir), "[song]\n")
			}

			err := removeSongDir(library, filepath.Join(root, tt.dir))
			if (err != nil) != tt.wantErr {
				t.Fatalf("removeSongDir err = %v, wantErr %v", err, tt.wantErr)
			}

			if gone := !dirExists(filepath.Join(root, tt.dir)); gone == tt.wantErr {
				t.Errorf("folder gone = %v, want %v", gone, !tt.wantErr)
			}
		})
	}
}
