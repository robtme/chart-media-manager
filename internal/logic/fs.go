package logic

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// caseInsensitiveFS is true where the default filesystem ignores case.
var caseInsensitiveFS = runtime.GOOS == goosDarwin || runtime.GOOS == goosWindows

// errNotSameDevice is Windows' ERROR_NOT_SAME_DEVICE, which a cross-drive rename returns instead of EXDEV.
const errNotSameDevice syscall.Errno = 17

const (
	goosDarwin  = "darwin"
	goosWindows = "windows"
	notesChart  = "notes.chart"
	notesMid    = "notes.mid"
	songINI     = "song.ini"
	// tempDirPrefix starts the name of every scratch folder CMM makes beside songs; scans skip them so a
	// leftover from a killed run is never indexed.
	tempDirPrefix = ".cmm-"
)

// ConfigDir is where the app keeps its database, logs, default archives and downloaded tools.
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}

	return filepath.Join(home, ".config", "chart-media-manager"), nil
}

// cachePath is where the app keeps name in the user cache dir, or "" when there is no cache dir.
func cachePath(name string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}

	return filepath.Join(dir, "chart-media-manager", name)
}

// OpenInFileBrowser reveals directory in the OS file manager.
func (s *Service) OpenInFileBrowser(directory string) error {
	// A song whose folder was removed outside the app keeps its row until the next index; open would
	// fail with a bare exit status, and explorer would silently open Documents instead.
	if !dirExists(directory) {
		return fmt.Errorf("folder %s no longer exists; index the library to drop missing songs", directory)
	}

	var cmd *exec.Cmd

	switch runtime.GOOS {
	case goosDarwin:
		cmd = exec.CommandContext(s.ctx, "open", directory)
	case goosWindows:
		cmd = exec.CommandContext(s.ctx, "explorer", directory)
	default:
		cmd = exec.CommandContext(s.ctx, "xdg-open", directory)
	}

	// explorer exits 1 even when the window opens, so its exit status means nothing.
	var exitErr *exec.ExitError
	if out, err := cmd.CombinedOutput(); err != nil && (runtime.GOOS != goosWindows || !errors.As(err, &exitErr)) {
		return fmt.Errorf("open file browser: %w: %s", err, strings.TrimSpace(string(out)))
	}

	return nil
}

// absClean returns the absolute, cleaned form of path.
func absClean(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("get absolute path: %w", err)
	}

	return abs, nil
}

// clearDir empties dir, so a fallback's copy doesn't land beside what a failed download left.
func clearDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read failed download: %w", err)
	}

	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return fmt.Errorf("clear failed download: %w", err)
		}
	}

	return nil
}

// copyDir copies the source directory tree into destination.
func copyDir(source string, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("stat source dir: %w", err)
	}

	if !info.IsDir() {
		return errors.New("source is not a directory")
	}

	if err = os.MkdirAll(destination, archive.DirMode); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	if err = filepath.WalkDir(source, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(source, path)
		if err != nil {
			return fmt.Errorf("get relative path: %w", err)
		}

		if relPath == "." {
			return nil
		}

		targetPath := filepath.Join(destination, relPath)

		if d.IsDir() {
			if err = os.MkdirAll(targetPath, archive.DirMode); err != nil {
				return fmt.Errorf("create directory: %w", err)
			}

			return nil
		}

		return copyFile(path, targetPath)
	}); err != nil {
		return fmt.Errorf("walk source: %w", err)
	}

	return nil
}

// copyFile copies a file from src to dst. The destination's Close error is returned because a
// failed flush there is the only sign of a short write, and moveDir deletes the source afterwards.
func copyFile(src string, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open source file: %w", err)
	}
	defer srcFile.Close()

	info, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("stat source file: %w", err)
	}

	dstFile, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("open destination file: %w", err)
	}

	if _, err = io.Copy(dstFile, srcFile); err != nil {
		return errors.Join(fmt.Errorf("copy file data: %w", err), dstFile.Close())
	}

	if err = dstFile.Close(); err != nil {
		return fmt.Errorf("close destination file: %w", err)
	}

	return nil
}

// dirExists reports whether the given path exists and is a directory.
func dirExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// fileExists reports whether path exists and is not a directory.
func fileExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && !info.IsDir()
}

// findFold returns the path of the file in dir named name in any letter case (charters ship Notes.chart
// and Song.ini), or dir/name and false when there is none.
func findFold(dir string, name string) (string, bool) {
	exact := filepath.Join(dir, name)
	if fileExists(exact) {
		return exact, true
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return exact, false
	}

	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(entry.Name(), name) {
			return filepath.Join(dir, entry.Name()), true
		}
	}

	return exact, false
}

// findNotes returns a song folder's notes file and whether it's a notes.mid: a song has one, and
// notes.chart wins when both exist. The path is empty when there's neither.
func findNotes(dir string) (string, bool) {
	if path, ok := findFold(dir, notesChart); ok {
		return path, false
	}

	if path, ok := findFold(dir, notesMid); ok {
		return path, true
	}

	return "", false
}

// findSongINIs returns every song.ini under root, matched case-insensitively.
func findSongINIs(root string) ([]string, error) {
	var paths []string

	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.EqualFold(d.Name(), songINI) {
			paths = append(paths, path)
		}

		return nil
	}); err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}

	return paths, nil
}

// hasSongINI reports whether any song.ini lies under root, stopping at the first. A root that doesn't
// exist has none.
func hasSongINI(root string) (bool, error) {
	// A symlinked root walks as a single file, so the walk starts at its target.
	realRoot, err := filepath.EvalSymlinks(root)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("resolve %s: %w", root, err)
	}

	var found bool

	if err = filepath.WalkDir(realRoot, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.EqualFold(d.Name(), songINI) {
			found = true

			return filepath.SkipAll
		}

		return nil
	}); err != nil {
		return false, fmt.Errorf("walk %s: %w", root, err)
	}

	return found, nil
}

// isEmptyDir reports whether path holds nothing but OS clutter files.
func isEmptyDir(path string) bool {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false
	}

	for _, entry := range entries {
		switch strings.ToLower(entry.Name()) {
		case ".ds_store", "desktop.ini", "thumbs.db":
		default:
			return false
		}
	}

	return true
}

// isWithin reports whether path is root or lies inside it. Both must be absolute and clean; a plain
// prefix check would treat /x/Songs-Old as inside /x/Songs.
func isWithin(root string, path string) bool {
	rel, err := filepath.Rel(root, path)

	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// moveDir moves src to dst, copying when a rename crosses devices (e.g. across drives). It refuses
// destinations that exist or sit inside src, so a failed rename can never merge into or recurse
// through a tree.
func (s *Service) moveDir(src string, dst string) error {
	absSrc, err := absClean(src)
	if err != nil {
		return err
	}

	absDst, err := absClean(dst)
	if err != nil {
		return err
	}

	if isWithin(absSrc, absDst) {
		return fmt.Errorf("move %s into itself", absSrc)
	}

	if _, err = os.Lstat(absDst); err == nil {
		return fmt.Errorf("destination %s already exists", absDst)
	}

	err = os.Rename(absSrc, absDst)
	if err == nil {
		return nil
	}

	// Any other rename error moved nothing, so only a cross-device one falls back to copying.
	if !errors.Is(err, syscall.EXDEV) && (runtime.GOOS != goosWindows || !errors.Is(err, errNotSameDevice)) {
		return fmt.Errorf("rename: %w", err)
	}

	// The copy lands in a sibling and is renamed into place, so a kill mid-copy never leaves a truncated
	// song at the destination.
	tmp, err := os.MkdirTemp(filepath.Dir(absDst), tempDirPrefix+"move-*")
	if err != nil {
		return fmt.Errorf("create temp directory: %w", err)
	}

	// MkdirTemp creates 0700; the song folder takes archive.DirMode like every copyDir destination.
	if err = os.Chmod(tmp, archive.DirMode); err == nil {
		err = copyDir(absSrc, tmp)
	}

	if err == nil {
		err = os.Rename(tmp, absDst)
	}

	if err != nil {
		if removeErr := os.RemoveAll(tmp); removeErr != nil {
			s.logger.Warn().Err(removeErr).Str("directory", tmp).Msg("Failed to remove partial copy")
		}

		return fmt.Errorf("copy during move: %w", err)
	}

	if err = os.RemoveAll(absSrc); err != nil {
		s.logger.Warn().Err(err).Str("directory", absSrc).Msg("Failed to remove source directory after copy")
	}

	return nil
}

// moveSong moves a song's folder to dst, or a free variant of it, and points song at where it landed,
// relative to the root archived picks.
func (s *Service) moveSong(library *model.Library, song *model.Song, dst string, archived bool) error {
	src, err := songAbsDir(library, song)
	if err != nil {
		return err
	}

	final, err := s.moveToFreeDir(src, dst)
	if err != nil {
		return err
	}

	song.Directory, song.Archived = final, archived

	// The folder has already moved, so the row must follow it; songAbsDir resolves an absolute one too.
	if rel, err := songRelDir(library, song); err == nil {
		song.Directory = rel
	}

	return nil
}

// moveToFreeDir moves a song folder to dst, or a numbered variant when dst is taken, creating its parents,
// and returns where it landed. On failure the folder is put back where it was.
func (s *Service) moveToFreeDir(src string, dst string) (string, error) {
	final, err := uniqueDir(dst)
	if err != nil {
		return "", err
	}

	if final != dst {
		s.logger.Info().Str("original", dst).Str("collided", final).Msg("Destination already exists, using numeric suffix")
	}

	original := src

	// The pattern can target a folder inside the song's own (lib/Metallica -> lib/Metallica/Album/One),
	// so step it out to a sibling first; moving a folder into itself recurses forever.
	if isWithin(src, final) {
		tmp, err := uniqueDir(src + ".cmm-organize")
		if err != nil {
			return "", err
		}

		if err = os.Rename(src, tmp); err != nil {
			return "", fmt.Errorf("stage folder: %w", err)
		}

		src = tmp
	}

	if err := os.MkdirAll(filepath.Dir(final), archive.DirMode); err != nil {
		s.unstage(src, original)

		return "", fmt.Errorf("create parent directories: %w", err)
	}

	if err := s.moveDir(src, final); err != nil {
		s.unstage(src, original)

		return "", fmt.Errorf("move folder: %w", err)
	}

	return final, nil
}

// overlaps reports whether either path is, contains or sits inside the other, ignoring case where the
// filesystem does.
func overlaps(a string, b string) (bool, error) {
	absA, err := absClean(a)
	if err != nil {
		return false, err
	}

	absB, err := absClean(b)
	if err != nil {
		return false, err
	}

	if caseInsensitiveFS {
		absA, absB = strings.ToLower(absA), strings.ToLower(absB)
	}

	return isWithin(absA, absB) || isWithin(absB, absA), nil
}

// removeEmptyDirs deletes folders under root holding nothing but OS clutter (.DS_Store and the like).
func (s *Service) removeEmptyDirs(root string) error {
	absRoot, err := absClean(root)
	if err != nil {
		return err
	}

	// A symlinked root walks as a single file, so the walk starts at its target.
	if absRoot, err = filepath.EvalSymlinks(absRoot); err != nil {
		return fmt.Errorf("resolve %s: %w", root, err)
	}

	var dirs []string

	if err = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() && path != absRoot {
			dirs = append(dirs, path)
		}

		return nil
	}); err != nil {
		return fmt.Errorf("walk directory: %w", err)
	}

	// WalkDir lists parents before children, so the reverse removes children first and a parent left
	// empty by them goes too.
	for _, path := range slices.Backward(dirs) {
		if isEmptyDir(path) {
			if err = os.RemoveAll(path); err != nil {
				s.logger.Warn().Err(err).Str("path", path).Msg("Failed to remove empty directory")
			}
		}
	}

	return nil
}

// songAbsDir resolves a stored song directory: archived songs are relative to the archive root,
// everything else to the library path.
func songAbsDir(library *model.Library, song *model.Song) (string, error) {
	if filepath.IsAbs(song.Directory) {
		return song.Directory, nil
	}

	if song.Archived {
		archivePath, err := getArchivePath(library)
		if err != nil {
			return "", err
		}

		return filepath.Join(archivePath, song.Directory), nil
	}

	return filepath.Join(library.Path, song.Directory), nil
}

// songRelDir is the inverse of songAbsDir.
func songRelDir(library *model.Library, song *model.Song) (string, error) {
	if !filepath.IsAbs(song.Directory) {
		return song.Directory, nil
	}

	root := library.Path
	if song.Archived {
		var err error

		if root, err = getArchivePath(library); err != nil {
			return "", err
		}
	}

	rel, err := filepath.Rel(root, song.Directory)
	if err != nil {
		return "", fmt.Errorf("relative song directory: %w", err)
	}

	return rel, nil
}

// uniqueDir returns path, or path with the first free " (n)" suffix when it already exists. A stat
// error other than not-exist (e.g. a name too long) is returned, as no suffix would cure it.
func uniqueDir(path string) (string, error) {
	candidate := path

	for i := 1; ; i++ {
		_, err := os.Lstat(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			return candidate, nil
		}

		if err != nil {
			return "", fmt.Errorf("stat %s: %w", candidate, err)
		}

		candidate = fmt.Sprintf("%s (%d)", path, i)
	}
}

// unstage puts a folder moveToFreeDir stepped aside back where it was.
func (s *Service) unstage(staged string, original string) {
	if staged == original {
		return
	}

	if err := os.Rename(staged, original); err != nil {
		s.logger.Error().Err(err).Str("from", staged).Str("to", original).Msg("Failed to restore staged folder")
	}
}

// writeFileAtomic writes through a temporary file of its own, so a crash never leaves a torn file and two
// writers of the same path can't interleave. A file it replaces keeps its permissions, as a game or
// server running as another user may need to read it; a new one is private to this user.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}

	if info, statErr := os.Stat(path); statErr == nil {
		if err = tmp.Chmod(info.Mode().Perm()); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())

			return fmt.Errorf("keep permissions: %w", err)
		}
	}

	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write: %w", err)
	}

	if err = tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("close: %w", err)
	}

	if err = os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("replace: %w", err)
	}

	return nil
}
