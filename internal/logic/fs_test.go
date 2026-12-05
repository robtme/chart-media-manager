package logic

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMoveDir(t *testing.T) {
	tests := []struct {
		name    string
		dst     string
		wantErr bool
	}{
		{name: "into itself", dst: filepath.Join("src", "inner"), wantErr: true},
		{name: "onto an existing directory", dst: "existing", wantErr: true},
		{name: "to a fresh path", dst: "dst"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "src")

			writeSong(t, src, "[song]\n")
			writeSong(t, filepath.Join(root, "existing"), "[song]\n")

			if err := (&Service{}).moveDir(src, filepath.Join(root, tt.dst)); (err != nil) != tt.wantErr {
				t.Errorf("moveDir to %s: err = %v, wantErr %v", tt.dst, err, tt.wantErr)
			}
		})
	}
}

func TestUniqueDir(t *testing.T) {
	root := t.TempDir()
	writeSong(t, filepath.Join(root, "taken"), "[song]\n")

	tests := []struct {
		name    string
		path    string
		want    string
		wantErr bool
	}{
		{name: "free", path: filepath.Join(root, "free"), want: filepath.Join(root, "free")},
		{name: "taken", path: filepath.Join(root, "taken"), want: filepath.Join(root, "taken (1)")},
		{name: "name too long", path: filepath.Join(root, strings.Repeat("a", 300)), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := uniqueDir(tt.path)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("uniqueDir(%s) = %q, %v; want %q, wantErr %v", tt.name, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestFindFold(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"Notes.chart", "song.ini"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Mkdir(filepath.Join(dir, "NOTES.MID"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		file   string
		want   string
		wantOK bool
	}{
		{name: "other case", file: "notes.chart", want: "Notes.chart", wantOK: true},
		{name: "exact", file: "song.ini", want: "song.ini", wantOK: true},
		{name: "missing", file: "notes.txt", want: "notes.txt"},
		{name: "directory", file: "notes.mid", want: "notes.mid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := findFold(dir, tt.file)
			if !strings.EqualFold(got, filepath.Join(dir, tt.want)) || ok != tt.wantOK {
				t.Errorf("findFold(%q) = %q, %v; want %q, %v", tt.file, got, ok, filepath.Join(dir, tt.want), tt.wantOK)
			}
		})
	}
}

func TestCopyDir(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")

	writeSong(t, filepath.Join(src, "nested"), "[song]\nname = Nested\n")

	if err := os.WriteFile(filepath.Join(src, "notes.chart"), []byte("chart"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		src     string
		want    map[string]string
		wantErr bool
	}{
		{name: "whole tree", src: src, want: map[string]string{"notes.chart": "chart", "nested/song.ini": "[song]\nname = Nested\n"}},
		{name: "missing source", src: filepath.Join(root, "missing"), wantErr: true},
		{name: "source is a file", src: filepath.Join(root, "file"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "dst")

			if err := copyDir(tt.src, dst); (err != nil) != tt.wantErr {
				t.Fatalf("copyDir err = %v, wantErr %v", err, tt.wantErr)
			}

			for rel, content := range tt.want {
				if got, err := os.ReadFile(filepath.Join(dst, rel)); err != nil || string(got) != content {
					t.Errorf("%s = %q (%v), want %q", rel, got, err, content)
				}
			}
		})
	}
}

func TestMoveToFreeDir(t *testing.T) {
	tests := []struct {
		// dst is relative to the test's root; it may sit inside src.
		name string
		dst  string
		// want is where the folder lands, relative to the root.
		want string
		// blocker is a file made at this path, so a destination below it can't be created.
		blocker string
		// taken is a folder made at dst first.
		taken   bool
		wantErr bool
	}{
		{name: "free destination", dst: filepath.Join("lib", "Artist", "Song"), want: filepath.Join("lib", "Artist", "Song")},
		{name: "taken destination gets a suffix", dst: filepath.Join("lib", "Song"), taken: true, want: filepath.Join("lib", "Song (1)")},
		{name: "destination inside the song's own folder", dst: filepath.Join("src", "Album", "Song"), want: filepath.Join("src", "Album", "Song")},
		{name: "parent can't be created", dst: filepath.Join("blocked", "Song"), blocker: "blocked", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "src")

			writeSong(t, src, "[song]\nname = Moved\n")

			if tt.taken {
				writeSong(t, filepath.Join(root, tt.dst), "[song]\nname = Other\n")
			}

			if tt.blocker != "" {
				if err := os.WriteFile(filepath.Join(root, tt.blocker), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			final, err := (&Service{}).moveToFreeDir(src, filepath.Join(root, tt.dst))
			if (err != nil) != tt.wantErr {
				t.Fatalf("moveToFreeDir err = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				// A failed move leaves the song where it was.
				if !fileExists(filepath.Join(src, songINI)) {
					t.Fatal("song missing from its original folder after a failed move")
				}

				return
			}

			if final != filepath.Join(root, tt.want) || !fileExists(filepath.Join(final, songINI)) {
				t.Errorf("final = %q, want %q holding the song", final, filepath.Join(root, tt.want))
			}
		})
	}
}

func TestUnstage(t *testing.T) {
	tests := []struct {
		name   string
		staged bool
	}{
		{name: "puts a staged folder back", staged: true},
		{name: "leaves an unstaged folder alone"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			original := filepath.Join(root, "song")
			staged := original

			if tt.staged {
				staged = original + ".cmm-organize"
			}

			writeSong(t, staged, "[song]\n")

			(&Service{}).unstage(staged, original)

			if !fileExists(filepath.Join(original, songINI)) {
				t.Errorf("song not at %s after unstage", original)
			}
		})
	}
}

func TestWriteFileAtomic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no unix file modes")
	}

	tests := []struct {
		name string
		// existing is the mode of a file already at the path, or 0 for none.
		existing os.FileMode
		wantMode os.FileMode
	}{
		{name: "new file is private", wantMode: 0o600},
		{name: "replaced file keeps its mode", existing: 0o644, wantMode: 0o644},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "made", "on", "demand")
			path := filepath.Join(dir, "file.txt")

			if tt.existing != 0 {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(path, []byte("old"), tt.existing); err != nil {
					t.Fatal(err)
				}

				if err := os.Chmod(path, tt.existing); err != nil {
					t.Fatal(err)
				}
			}

			if err := writeFileAtomic(path, []byte("new")); err != nil {
				t.Fatal(err)
			}

			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != tt.wantMode {
				t.Fatalf("mode = %v (%v), want %v", info.Mode().Perm(), err, tt.wantMode)
			}

			if got, _ := os.ReadFile(path); string(got) != "new" {
				t.Errorf("content = %q, want new", got)
			}

			if entries, _ := os.ReadDir(dir); len(entries) != 1 {
				t.Errorf("dir holds %d entries, want only the file (no temp leftovers)", len(entries))
			}
		})
	}
}

func TestClearDir(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T) string
		wantErr bool
	}{
		{name: "empties the folder", setup: func(t *testing.T) string {
			dir := t.TempDir()
			writeSong(t, filepath.Join(dir, "Song"), "[song]\nname = A\n")

			return dir
		}},
		{name: "missing folder", setup: func(t *testing.T) string { return filepath.Join(t.TempDir(), "gone") }},
		{name: "unreadable path", wantErr: true, setup: func(t *testing.T) string {
			if runtime.GOOS == "windows" {
				t.Skip("Windows clears a file without an error")
			}

			file := filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}

			return file
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.setup(t)

			if err := clearDir(dir); (err != nil) != tt.wantErr {
				t.Fatalf("clearDir() = %v, wantErr %t", err, tt.wantErr)
			}

			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("%d entries left in the folder", len(entries))
			}
		})
	}
}

func TestRemoveEmptyDirs(t *testing.T) {
	tmpDir := t.TempDir()

	// Create structure:
	// root/
	//   empty/
	//   deeply/nested/empty/
	//   system-files/ (only contains .DS_Store)
	//   non-empty/ (contains a real file)
	// nested-system/ (contains a dir that only contains desktop.ini).

	dirs := []string{
		"empty",
		"deeply/nested/empty",
		"system-files",
		"non-empty",
		"nested-system/subdir",
	}

	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(tmpDir, d), 0o755); err != nil {
			t.Fatalf("create dir %s: %v", d, err)
		}
	}

	// Add files.
	files := []struct {
		path    string
		content string
	}{
		{filepath.Join("system-files", ".DS_Store"), "junk"},
		{filepath.Join("non-empty", "song.ini"), "data"},
		{filepath.Join("nested-system", "subdir", "desktop.ini"), "junk"},
	}

	for _, f := range files {
		if err := os.WriteFile(filepath.Join(tmpDir, f.path), []byte(f.content), 0o644); err != nil {
			t.Fatalf("write file %s: %v", f.path, err)
		}
	}

	s := &Service{}
	if err := s.removeEmptyDirs(tmpDir); err != nil {
		t.Fatalf("removeEmptyDirs failed: %v", err)
	}

	// Check results.
	check := []struct {
		path   string
		exists bool
	}{
		{"empty", false},
		{"deeply", false},
		{"system-files", false},
		{"non-empty", true},
		{"non-empty/song.ini", true},
		{"nested-system", false},
	}

	for _, c := range check {
		_, err := os.Stat(filepath.Join(tmpDir, c.path))
		exists := !os.IsNotExist(err)
		if exists != c.exists {
			t.Errorf("expected %s existence to be %v, got %v", c.path, c.exists, exists)
		}
	}
}

func TestOverlaps(t *testing.T) {
	root := t.TempDir()

	tests := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{name: "same path", a: root, b: root, want: true},
		{name: "inside", a: filepath.Join(root, "sub"), b: root, want: true},
		{name: "contains", a: root, b: filepath.Join(root, "sub"), want: true},
		{name: "sibling with a shared prefix", a: filepath.Join(root, "Songs"), b: filepath.Join(root, "Songs-Old")},
		{name: "different case", a: strings.ToUpper(root), b: root, want: caseInsensitiveFS},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := overlaps(tt.a, tt.b); err != nil || got != tt.want {
				t.Errorf("overlaps(%q, %q) = %t, %v; want %t", tt.a, tt.b, got, err, tt.want)
			}
		})
	}
}

func TestCachePath(t *testing.T) {
	got := cachePath("art")
	if got == "" {
		t.Skip("no user cache dir")
	}

	if filepath.Base(got) != "art" || filepath.Base(filepath.Dir(got)) != "chart-media-manager" {
		t.Errorf("cachePath(art) = %q, want .../chart-media-manager/art", got)
	}
}
