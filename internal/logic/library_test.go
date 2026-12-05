package logic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestCreateLibrary(t *testing.T) {
	s, _ := newTestService(t)
	tmpDir := t.TempDir()

	tests := []struct {
		name string
		path string
		// mode creates path with these permissions first; 0 leaves it missing.
		mode    os.FileMode
		wantErr string
	}{
		{name: "writable path", path: "writable", mode: 0o755},
		{name: "missing path is created", path: filepath.Join("brand", "new", "nested")},
		// 0555 is enough unless the tests run as root.
		{name: "non-writable path", path: "readonly", mode: 0o555, wantErr: "check write permission"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.mode != 0 && runtime.GOOS == "windows" {
				t.Skip("permissions aren't enforced here")
			}

			path := filepath.Join(tmpDir, tt.path)

			if tt.mode != 0 {
				if err := os.Mkdir(path, tt.mode); err != nil {
					t.Fatalf("create dir: %v", err)
				}
			}

			err := s.CreateLibrary(context.Background(), &model.Library{Name: tt.name, Path: path, Type: model.LibraryLocal})

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("err = %v, want %q", err, tt.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}

			if info, err := os.Stat(path); err != nil || !info.IsDir() {
				t.Errorf("expected path %q to be a directory (err=%v)", path, err)
			}
		})
	}
}

func TestUpdateLibrary(t *testing.T) {
	ctx := context.Background()

	t.Run("non-writable path", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("permissions aren't enforced here")
		}

		s, lib := newTestService(t)

		readonly := filepath.Join(t.TempDir(), "readonly")
		if err := os.Mkdir(readonly, 0o555); err != nil {
			t.Fatalf("create dir: %v", err)
		}

		update := *lib
		update.Path = readonly

		err := s.UpdateLibrary(ctx, &update)
		if err == nil || !strings.Contains(err.Error(), "check write permission") {
			t.Errorf("expected write permission error on update, got: %v", err)
		}
	})

	t.Run("archive path overlapping the library", func(t *testing.T) {
		s, lib := newTestService(t)

		for _, archive := range []string{lib.Path, filepath.Join(lib.Path, "_archive"), filepath.Dir(lib.Path)} {
			update := *lib
			update.ArchivePath = archive

			if err := s.UpdateLibrary(ctx, &update); !errors.Is(err, model.ErrLibraryArchiveOverlap) {
				t.Errorf("archive %s: err = %v, want model.ErrLibraryArchiveOverlap", archive, err)
			}
		}
	})

	t.Run("invalid update leaves the archive in place", func(t *testing.T) {
		s, lib := newTestService(t)

		if err := os.MkdirAll(lib.ArchivePath, 0o755); err != nil {
			t.Fatal(err)
		}

		update := *lib
		update.Name = ""
		update.ArchivePath = filepath.Join(filepath.Dir(lib.ArchivePath), "Moved")

		if err := s.UpdateLibrary(ctx, &update); !errors.Is(err, model.ErrLibraryMissingName) {
			t.Fatalf("err = %v, want model.ErrLibraryMissingName", err)
		}

		if !dirExists(lib.ArchivePath) || dirExists(update.ArchivePath) {
			t.Fatal("archive moved even though the update was rejected")
		}
	})

	// A save from a copy loaded before sharing started mustn't stop it.
	t.Run("stale copy keeps sharing", func(t *testing.T) {
		s, lib := newTestService(t)

		shared, err := s.SetLibraryShared(ctx, lib.ID, true)
		if err != nil {
			t.Fatal(err)
		}

		update := *lib
		update.Name = "Renamed"

		if err = s.UpdateLibrary(ctx, &update); err != nil {
			t.Fatal(err)
		}

		if saved, err := s.FindLibraryByID(ctx, lib.ID); err != nil || saved.Name != "Renamed" || !saved.Served() || saved.Token != shared.Token {
			t.Fatalf("library = %+v (%v), want it renamed and still shared with token %q", saved, err, shared.Token)
		}
	})

	// Archived rows are relative to the archive root, so changing it must carry the tree along.
	t.Run("new archive path carries the archive", func(t *testing.T) {
		s, lib := newTestService(t)
		ini := "[song]\nname = Alpha\nartist = X\n"

		writeSong(t, filepath.Join(lib.Path, "A"), ini)
		writeSong(t, filepath.Join(lib.Path, "B"), ini)

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		if err := s.ExecuteCleanup(ctx, []string{lib.ID}, nil); err != nil {
			t.Fatal(err)
		}

		update := *lib
		update.ArchivePath = filepath.Join(filepath.Dir(lib.ArchivePath), "Moved", "Archive")

		if err := s.UpdateLibrary(ctx, &update); err != nil {
			t.Fatal(err)
		}

		_, archived := songCounts(t, s, lib.ID)
		if len(archived) != 1 || !isWithin(update.ArchivePath, archived[0].Directory) || !dirExists(archived[0].Directory) {
			t.Fatalf("archived song not carried to the new archive path: %+v", archived)
		}
	})

	t.Run("new URL drops the cached catalog", func(t *testing.T) {
		s, _ := newTestService(t)

		remote := &model.Library{Name: "Remote", Type: model.LibraryRemote, URL: "https://example.com/a.json"}
		if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, remote) }); err != nil {
			t.Fatal(err)
		}

		s.manifestCache[remote.ID] = cachedManifest{etag: "v1"}

		update := *remote
		update.URL = "https://example.com/b.json"

		if err := s.UpdateLibrary(ctx, &update); err != nil {
			t.Fatal(err)
		}

		if _, cached := s.manifestCache[remote.ID]; cached {
			t.Error("the old link's cached catalog survived the URL change")
		}
	})
}

// A remote or server library can't take a folder that already holds songs as the one it syncs into: a
// sync would delete every one its source doesn't list. The folder it already syncs into, and a local
// library's, are left alone.
func TestCheckSyncFolder(t *testing.T) {
	const ini = "[song]\nname = Wall\nartist = Good Kid\n"

	ctx := context.Background()

	tests := []struct {
		wantErr error
		name    string
		libType model.LibraryType
		// update saves an existing library, whose folder holds a song, instead of creating one.
		update bool
		// samePath keeps an updated library's folder; otherwise it moves to a new one.
		samePath bool
		// songs puts a song in the new folder first.
		songs bool
	}{
		{name: "remote created in a folder with songs", libType: model.LibraryRemote, songs: true, wantErr: model.ErrLibraryPathHasSongs},
		{name: "remote created in an empty folder", libType: model.LibraryRemote},
		{name: "local created in a folder with songs", libType: model.LibraryLocal, songs: true},
		{name: "remote moved to a folder with songs", libType: model.LibraryRemote, update: true, songs: true, wantErr: model.ErrLibraryPathHasSongs},
		{name: "remote moved to an empty folder", libType: model.LibraryRemote, update: true},
		{name: "remote keeping its folder", libType: model.LibraryRemote, update: true, samePath: true},
		{name: "local moved to a folder with songs", libType: model.LibraryLocal, update: true, songs: true},
		{name: "server moved to a folder with songs", libType: model.LibraryServer, update: true, songs: true, wantErr: model.ErrLibraryPathHasSongs},
		{name: "server keeping its folder", libType: model.LibraryServer, update: true, samePath: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, s, library := newServerPair(t, true)

			// Saving a library indexes it in the background, which must finish before the folders go.
			t.Cleanup(func() { _ = s.Shutdown() })

			if tt.libType != model.LibraryServer {
				library = &model.Library{Name: "Lib", Type: tt.libType, Path: filepath.Join(t.TempDir(), "Current"), URL: "http://127.0.0.1:1?token=x"}
			}

			target := filepath.Join(t.TempDir(), "Target")
			if tt.songs {
				writeSong(t, filepath.Join(target, "Wall"), ini)
			}

			if !tt.update {
				library.Path = target

				if err := s.CreateLibrary(ctx, library); !errors.Is(err, tt.wantErr) {
					t.Fatalf("CreateLibrary() = %v, want %v", err, tt.wantErr)
				}

				return
			}

			writeSong(t, filepath.Join(library.Path, "Wall"), ini)

			if tt.libType != model.LibraryServer {
				if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, library) }); err != nil {
					t.Fatal(err)
				}
			}

			update := *library
			update.Name = "Renamed"

			if !tt.samePath {
				update.Path = target
			}

			if err := s.UpdateLibrary(ctx, &update); !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateLibrary() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestIsPathInUse(t *testing.T) {
	s, lib := newTestService(t)

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "same path", path: lib.Path, want: true},
		{name: "inside a library", path: filepath.Join(lib.Path, "sub"), want: true},
		{name: "contains a library", path: filepath.Dir(lib.Path), want: true},
		{name: "unrelated", path: t.TempDir()},
		{name: "different case", path: strings.ToUpper(lib.Path), want: caseInsensitiveFS},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.isPathInUse(context.Background(), tt.path, "")
			if err != nil || got != tt.want {
				t.Errorf("isPathInUse(%q) = %t, %v; want %t", tt.path, got, err, tt.want)
			}
		})
	}
}

func TestCheckLibraryFolder(t *testing.T) {
	s, lib := newTestService(t)

	withSongs := t.TempDir()
	writeSong(t, withSongs, "[song]\n")

	tests := []struct {
		name    string
		library *model.Library
		wantErr error
	}{
		{name: "in use", library: &model.Library{Type: model.LibraryLocal, Path: lib.Path}, wantErr: model.ErrLibraryPathInUse},
		{name: "local with songs", library: &model.Library{Type: model.LibraryLocal, Path: withSongs}},
		{name: "remote with songs", library: &model.Library{Type: model.LibraryRemote, Path: withSongs}, wantErr: model.ErrLibraryPathHasSongs},
		{name: "server with songs", library: &model.Library{Type: model.LibraryServer, Path: withSongs}, wantErr: model.ErrLibraryPathHasSongs},
		{name: "server without a path", library: &model.Library{Type: model.LibraryServer}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := s.checkLibraryFolder(context.Background(), tt.library, ""); !errors.Is(err, tt.wantErr) {
				t.Errorf("checkLibraryFolder() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateArchivePath(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "library")

	tests := []struct {
		name    string
		archive string
		wantErr error
	}{
		{name: "no archive path"},
		{name: "outside the library", archive: filepath.Join(root, "archive")},
		{name: "inside the library", archive: filepath.Join(path, "archive"), wantErr: model.ErrLibraryArchiveOverlap},
		{name: "contains the library", archive: root, wantErr: model.ErrLibraryArchiveOverlap},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateArchivePath(&model.Library{Path: path, ArchivePath: tt.archive}); !errors.Is(err, tt.wantErr) {
				t.Errorf("validateArchivePath() = %v, want %v", err, tt.wantErr)
			}
		})
	}

	if caseInsensitiveFS {
		if err := validateArchivePath(&model.Library{Path: path, ArchivePath: filepath.Join(strings.ToUpper(path), "archive")}); !errors.Is(err, model.ErrLibraryArchiveOverlap) {
			t.Errorf("validateArchivePath() with a differing case = %v, want overlap", err)
		}
	}
}
