// Package onyx installs Onyx (https://github.com/mtolly/onyx) and uses it to convert Rock Band
// packages into Clone Hero songs.
package onyx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// Version is the pinned Onyx release. Bump it with assets, taking each digest from GitHub's release
// API (assets[].digest), and with the Dockerfile's ONYX_VERSION and ONYX_SHA256.
const Version = "20261016"

const (
	execMode = 0o755
	// maxTonalityMatch bounds an unsetTonality match, spaces between the key and value included.
	maxTonalityMatch = 64
	// markerFile records the installed release in installDir, so startup can skip a current install.
	markerFile = ".cmm-version"
	// scanWindow is how much of a package prepareSource reads at once.
	scanWindow = 1 << 20
)

// assets names each platform's release asset and its SHA-256 digest; a download is only installed when
// it matches. Windows takes the command-line build, a zip that installs without an admin prompt.
var assets = map[string]struct{ name, digest string }{
	"darwin/amd64":  {"onyx-" + Version + "-macos-x64.zip", "876aa65fa1b7f6ce1f30e2e6f4e5f8738e63cf4f0e5a535d4a64e55ad1021d19"},
	"darwin/arm64":  {"onyx-" + Version + "-macos-arm64.zip", "dbe19751a397a9605b13f7766b4b267526279a3e1c78fb7bf3e7610143d27af8"},
	"linux/amd64":   {"onyx-" + Version + "-linux-x64.AppImage", "dc9f8615489b69bbde2a318e17507760877b345897e41822d998e82f0669c193"},
	"windows/amd64": {"onyx-command-line-" + Version + "-windows-x64.zip", "d6131d67cef8d442590a618bcc2d582f5332fd0aa7077547a02f02d34958288c"},
	"windows/arm64": {"onyx-command-line-" + Version + "-windows-x64.zip", "d6131d67cef8d442590a618bcc2d582f5332fd0aa7077547a02f02d34958288c"},
}

// errChecksumMismatch means a download doesn't match its published digest, so it's never run.
var errChecksumMismatch = errors.New("onyx download checksum mismatch")

// ps3Magic starts every PS3 .pkg.
var ps3Magic = []byte("\x7fPKG")

// unsetTonality matches the "(song_tonality -1)" Magma writes for songs without a key.
var unsetTonality = regexp.MustCompile(`\('?song_tonality'?\s+-1\)`)

// Convert converts a song file to Clone Hero format using Onyx. It may rewrite or rename sourceFile.
func Convert(ctx context.Context, onyxPath string, sourceFile string, destDir string) error {
	if onyxPath == "" {
		return errors.New("onyx path not set")
	}

	if _, err := os.Stat(onyxPath); err != nil {
		return fmt.Errorf("onyx not found at %s: %w", onyxPath, err)
	}

	// Absolute, so a file name can never be read as an onyx flag.
	sourceFile, err := filepath.Abs(sourceFile)
	if err != nil {
		return fmt.Errorf("resolve source file: %w", err)
	}

	// Beside destDir, since the system temp dir is often a small RAM-backed tmpfs.
	tempDir, err := os.MkdirTemp(filepath.Dir(destDir), ".onyx-import-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	if sourceFile, err = prepareSource(sourceFile); err != nil {
		return err
	}

	// Onyx's import command writes <name>_import into the working directory.
	importCmd := exec.CommandContext(ctx, onyxPath, "import", sourceFile)
	importCmd.Dir = tempDir
	hideConsole(importCmd)

	importOutput, err := importCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("onyx import: %w (output: %s)", err, string(importOutput))
	}

	importDir, err := findImportDir(tempDir, sourceFile, string(importOutput))
	if err != nil {
		return err
	}

	if err = appendPSTarget(filepath.Join(importDir, "song.yml")); err != nil {
		return err
	}

	outZip := filepath.Join(tempDir, "out.zip")
	buildCmd := exec.CommandContext(ctx, onyxPath, "build", importDir, "--target", "ps", "--to", outZip)
	buildCmd.Dir = tempDir
	hideConsole(buildCmd)

	if output, err := buildCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("onyx build: %w (output: %s)", err, string(output))
	}

	if err = archive.ExtractFile(outZip, destDir); err != nil {
		return fmt.Errorf("extract onyx output: %w", err)
	}

	return nil
}

// Install installs the pinned Onyx release under installDir, replacing whatever is there, and returns
// the executable's path. installDir sits outside the app bundle, which is signed on macOS and read-only
// as an AppImage.
func Install(ctx context.Context, client *http.Client, installDir string) (string, error) {
	platform := runtime.GOOS + "/" + runtime.GOARCH

	asset, ok := assets[platform]
	if !ok {
		return "", fmt.Errorf("onyx is not available for %s", platform)
	}

	downloadDir := filepath.Dir(installDir)
	if err := os.MkdirAll(downloadDir, archive.DirMode); err != nil {
		return "", fmt.Errorf("create onyx directory: %w", err)
	}

	downloaded, err := downloadVerified(ctx, client, downloadDir, fmt.Sprintf("https://github.com/mtolly/onyx/releases/download/%s/%s", Version, asset.name), asset.digest)
	if err != nil {
		return "", err
	}
	defer os.Remove(downloaded)

	// Unpacked beside installDir and swapped in whole, so a failed unpack keeps the previous install and
	// an older release's files never mix with this one's.
	staging := installDir + ".new"
	if err = os.RemoveAll(staging); err != nil {
		return "", fmt.Errorf("remove stale onyx staging: %w", err)
	}
	defer os.RemoveAll(staging)

	if err = os.MkdirAll(staging, archive.DirMode); err != nil {
		return "", fmt.Errorf("create onyx directory: %w", err)
	}

	switch runtime.GOOS {
	case "windows":
		err = archive.ExtractOrSaveFile(downloaded, staging, asset.name)
	case "darwin":
		err = unpackMac(ctx, downloaded, staging)
	default:
		err = extractAppImage(ctx, downloaded, staging)
	}

	if err != nil {
		return "", err
	}

	if executable(staging) == "" {
		return "", errors.New("onyx executable missing from the download")
	}

	if err = os.WriteFile(filepath.Join(staging, markerFile), []byte(Version), archive.FileMode); err != nil {
		return "", fmt.Errorf("record onyx version: %w", err)
	}

	// The previous install is renamed aside rather than deleted, so a failed swap can restore it.
	previous := installDir + ".old"
	if err = os.RemoveAll(previous); err != nil {
		return "", fmt.Errorf("remove stale onyx backup: %w", err)
	}

	if err = os.Rename(installDir, previous); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("move previous onyx install aside: %w", err)
	}

	if err = os.Rename(staging, installDir); err != nil {
		_ = os.Rename(previous, installDir)

		return "", fmt.Errorf("move onyx install into place: %w", err)
	}

	_ = os.RemoveAll(previous)

	return executable(installDir), nil
}

// Installed returns the Onyx executable under installDir, and whether it's the pinned release.
func Installed(installDir string) (string, bool) {
	path := executable(installDir)
	marker, err := os.ReadFile(filepath.Join(installDir, markerFile))

	return path, path != "" && err == nil && string(marker) == Version
}

// appendPSTarget adds the Phase Shift build target onyx build needs to song.yml.
func appendPSTarget(songYAML string) error {
	f, err := os.OpenFile(songYAML, os.O_APPEND|os.O_WRONLY, archive.FileMode)
	if err != nil {
		return fmt.Errorf("open song.yml: %w", err)
	}

	if _, err = f.WriteString("\n  ps:\n    game: ps\n"); err != nil {
		return errors.Join(fmt.Errorf("append to song.yml: %w", err), f.Close())
	}

	if err = f.Close(); err != nil {
		return fmt.Errorf("close song.yml: %w", err)
	}

	return nil
}

// blankTonality overwrites each unsetTonality match in f with spaces and reports whether f starts with
// ps3Magic. Windows overlap by maxTonalityMatch, so a match across a window boundary is still found.
func blankTonality(f *os.File) (bool, error) {
	head := make([]byte, len(ps3Magic))
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read source file: %w", err)
	}

	isPS3 := bytes.Equal(head[:n], ps3Magic)
	buf := make([]byte, scanWindow)

	for off := int64(0); ; off += scanWindow - maxTonalityMatch {
		n, err = f.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			return false, fmt.Errorf("read source file: %w", err)
		}

		for _, m := range unsetTonality.FindAllIndex(buf[:n], -1) {
			if _, err = f.WriteAt(bytes.Repeat([]byte(" "), m[1]-m[0]), off+int64(m[0])); err != nil {
				return false, fmt.Errorf("write source file: %w", err)
			}
		}

		if n < scanWindow {
			return isPS3, nil
		}
	}
}

func dirExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// downloadVerified streams url to a temp file in dir, failing unless its SHA-256 matches wantDigest. A
// wrong body (an error page) fails the same check. The download is large, so dir is on the install's disk
// rather than the often RAM-backed system temp dir.
func downloadVerified(ctx context.Context, client *http.Client, dir string, url string, wantDigest string) (string, error) {
	file, err := os.CreateTemp(dir, "onyx-download-*"+filepath.Ext(url))
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}

	hash := sha256.New()

	_, err = httpclient.GetFile(ctx, client, url, io.MultiWriter(file, hash))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		_ = os.Remove(file.Name())

		return "", fmt.Errorf("download onyx: %w", err)
	}

	if got := hex.EncodeToString(hash.Sum(nil)); got != wantDigest {
		_ = os.Remove(file.Name())

		return "", fmt.Errorf("%w: got %s", errChecksumMismatch, got)
	}

	return file.Name(), nil
}

// executable finds Onyx's executable in an install, or returns "".
func executable(installDir string) string {
	switch runtime.GOOS {
	case "linux":
		if path := filepath.Join(installDir, "squashfs-root", "AppRun"); fileExists(path) {
			return path
		}

		return ""
	case "windows":
		return findFile(installDir, "onyx.exe")
	default:
		return findFile(installDir, ".app/Contents/MacOS/onyx")
	}
}

// extractAppImage unpacks the AppImage into installDir/squashfs-root, so Onyx runs without FUSE, which
// headless servers and newer distributions often lack.
func extractAppImage(ctx context.Context, appImage string, installDir string) error {
	if err := os.Chmod(appImage, execMode); err != nil {
		return fmt.Errorf("make onyx appimage executable: %w", err)
	}

	cmd := exec.CommandContext(ctx, appImage, "--appimage-extract")
	cmd.Dir = installDir

	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("extract onyx appimage: %w (output: %s)", err, output)
	}

	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && !info.IsDir()
}

// findFile returns the first file under root whose slash path ends in suffix, or "".
func findFile(root string, suffix string) string {
	var found string

	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(filepath.ToSlash(path), suffix) {
			found = path

			return filepath.SkipAll
		}

		return nil
	})

	return found
}

// findImportDir locates the folder onyx import created. Its output format varies by version, so the
// reported path is tried first, then the conventional names.
func findImportDir(tempDir string, sourceFile string, output string) (string, error) {
	lines := strings.Split(output, "\n")

	for i, line := range lines {
		if !strings.Contains(line, "Done! Created files:") || i+1 >= len(lines) {
			continue
		}

		if parsed := strings.TrimSpace(lines[i+1]); parsed != "" {
			if !filepath.IsAbs(parsed) {
				parsed = filepath.Join(tempDir, parsed)
			}

			if dirExists(parsed) {
				return parsed, nil
			}
		}
	}

	baseName := filepath.Base(sourceFile)
	stem := strings.TrimSuffix(baseName, filepath.Ext(baseName))

	for _, candidate := range []string{
		filepath.Join(tempDir, baseName+"_import"),
		filepath.Join(tempDir, stem+"_import"),
		filepath.Join(filepath.Dir(sourceFile), stem+"_import"),
	} {
		if dirExists(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("onyx import did not create an import directory (output: %s)", output)
}

// prepareSource works around inputs Onyx rejects and returns the path to import. Onyx only accepts 0 or
// 1 for song_tonality, so unsetTonality fails the whole song ("Couldn't find a song"); blanking it with
// spaces keeps the package's layout intact. Onyx also only recognizes PS3 packages by extension. The file
// is scanned in windows, so a large package never sits in memory.
func prepareSource(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return "", fmt.Errorf("open source file: %w", err)
	}

	isPS3, err := blankTonality(f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return "", err
	}

	if isPS3 && !strings.EqualFold(filepath.Ext(path), ".pkg") {
		if err = os.Rename(path, path+".pkg"); err != nil {
			return "", fmt.Errorf("rename PS3 package: %w", err)
		}

		path += ".pkg"
	}

	return path, nil
}

// unpackMac unpacks the app with ditto, which keeps the bundle's symlinks and exec bits that the
// hardened song-pack extractor deliberately drops.
func unpackMac(ctx context.Context, zipPath string, installDir string) error {
	if output, err := exec.CommandContext(ctx, "ditto", "-x", "-k", zipPath, installDir).CombinedOutput(); err != nil {
		return fmt.Errorf("unpack onyx: %w (output: %s)", err, output)
	}

	return nil
}
