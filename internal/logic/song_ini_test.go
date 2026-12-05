package logic

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"gopkg.in/ini.v1"
)

func TestSaveSongINI(t *testing.T) {
	tests := []struct {
		name string
		// existing is a song.ini already on disk whose mode must be kept.
		existing string
		mode     os.FileMode
	}{
		{name: "replaces a file in place keeping its mode", existing: "[song]\nname = Old\n", mode: 0o644},
		{name: "creates a missing file with the song file mode", mode: archive.FileMode},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, songINI)

			if tt.existing != "" {
				if err := os.WriteFile(path, []byte(tt.existing), tt.mode); err != nil {
					t.Fatal(err)
				}

				if err := os.Chmod(path, tt.mode); err != nil {
					t.Fatal(err)
				}
			}

			cfg := ini.Empty()
			setINIValue(songSection(cfg), "name", "New")

			if err := saveSongINI(cfg, path); err != nil {
				t.Fatal(err)
			}

			loaded, err := loadSongINI(path)
			if err != nil || iniValue(songSection(loaded), "name") != "New" {
				t.Fatalf("reloaded name = %q (%v), want New", iniValue(songSection(loaded), "name"), err)
			}

			if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != tt.mode) {
				t.Errorf("mode = %v (%v), want %v", info.Mode().Perm(), err, tt.mode)
			}

			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("dir holds %d entries, want only song.ini", len(entries))
			}
		})
	}
}
