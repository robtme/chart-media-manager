package onyx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/archive"
)

func TestDownloadVerified(t *testing.T) {
	payload := []byte("onyx binary")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	sum := sha256.Sum256(payload)
	dir := t.TempDir()

	tests := []struct {
		wantErr error
		name    string
		digest  string
	}{
		{name: "matching digest", digest: hex.EncodeToString(sum[:])},
		{name: "checksum mismatch", digest: "00", wantErr: errChecksumMismatch},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := downloadVerified(context.Background(), srv.Client(), dir, srv.URL+"/onyx.zip", tt.digest)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if err != nil {
				return
			}

			defer os.Remove(path)

			if filepath.Dir(path) != dir {
				t.Errorf("downloaded to %s, want it in %s", path, dir)
			}

			if got, _ := os.ReadFile(path); string(got) != string(payload) {
				t.Fatalf("downloaded %q", got)
			}
		})
	}
}

func TestPrepareSource(t *testing.T) {
	dir := t.TempDir()
	unset := "(song_tonality -1)"

	// The match starts just before the second window's offset, so only the overlap finds it whole.
	pad := strings.Repeat("x", scanWindow-maxTonalityMatch-5)

	tests := []struct {
		name, in, want, wantPath string
	}{
		{name: "across window boundary", in: pad + unset + "tail", want: pad + strings.Repeat(" ", len(unset)) + "tail", wantPath: "boundary"},
		{name: "unset tonality", in: "(a 1)\n" + unset + "\n('song_tonality' 1)", want: "(a 1)\n" + strings.Repeat(" ", len(unset)) + "\n('song_tonality' 1)", wantPath: "unset"},
		{name: "ps3", in: "\x7fPKG", want: "\x7fPKG", wantPath: "ps3.pkg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(dir, strings.TrimSuffix(tt.wantPath, ".pkg"))
			if err := os.WriteFile(path, []byte(tt.in), 0o600); err != nil {
				t.Fatal(err)
			}

			got, err := prepareSource(path)
			if err != nil {
				t.Fatal(err)
			}

			if got != filepath.Join(dir, tt.wantPath) {
				t.Fatalf("path = %s, want %s", got, tt.wantPath)
			}

			if data, _ := os.ReadFile(got); string(data) != tt.want {
				t.Fatalf("got %q, want %q", data, tt.want)
			}
		})
	}
}

// A current install is recognized only with this release's marker beside an executable.
func TestInstalled(t *testing.T) {
	dir := t.TempDir()

	exe := map[string]string{
		"linux":   filepath.Join(dir, "squashfs-root", "AppRun"),
		"windows": filepath.Join(dir, "onyx", "onyx.exe"),
	}[runtime.GOOS]
	if exe == "" {
		exe = filepath.Join(dir, "Onyx.app", "Contents", "MacOS", "onyx")
	}

	if _, current := Installed(dir); current {
		t.Fatal("an empty dir isn't an install")
	}

	if err := os.MkdirAll(filepath.Dir(exe), archive.DirMode); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(exe, nil, execMode); err != nil {
		t.Fatal(err)
	}

	if path, current := Installed(dir); current || path != exe {
		t.Fatalf("without a marker: Installed = %q, %v; want the path, not current", path, current)
	}

	if err := os.WriteFile(filepath.Join(dir, markerFile), []byte("19990101"), archive.FileMode); err != nil {
		t.Fatal(err)
	}

	if _, current := Installed(dir); current {
		t.Fatal("an older release isn't current")
	}

	if err := os.WriteFile(filepath.Join(dir, markerFile), []byte(Version), archive.FileMode); err != nil {
		t.Fatal(err)
	}

	if path, current := Installed(dir); !current || path != exe {
		t.Fatalf("Installed = %q, %v; want %q, current", path, current, exe)
	}
}
