package logic

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadFromHost(t *testing.T) {
	var packed bytes.Buffer

	zipped := zip.NewWriter(&packed)

	entry, err := zipped.Create("Song/song.ini")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = entry.Write([]byte("[song]\nname = Song\n")); err != nil {
		t.Fatal(err)
	}

	if err = zipped.Close(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		body []byte
		// taken is a folder already in the destination under the name the download would be saved as.
		taken string
		want  string
	}{
		{name: "an archive is extracted and its lone folder lifted", body: packed.Bytes(), want: "song.ini"},
		{
			// The host reports no file name, so the title names the saved file.
			name:  "anything else is saved whole as the title",
			body:  []byte("this is not a zip file but it is long enough to pass the check"),
			taken: "archive.bin",
			want:  "archive.bin.bin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(tt.body)
			}))
			defer server.Close()

			s := &Service{hostClient: server.Client()}
			destDir := filepath.Join(t.TempDir(), "song_folder")

			if err := os.MkdirAll(filepath.Join(destDir, tt.taken), 0o755); err != nil {
				t.Fatal(err)
			}

			if err := downloadFromHost(context.Background(), s.hostClient, server.URL, "archive.bin", destDir); err != nil {
				t.Fatalf("downloadFromHost: %v", err)
			}

			if info, err := os.Stat(filepath.Join(destDir, tt.want)); err != nil || info.IsDir() {
				t.Errorf("%s was not saved: %v", tt.want, err)
			}

			// The staging folder is gone, or the song would index with it inside.
			if leftovers, _ := filepath.Glob(filepath.Join(destDir, ".host-download-*")); len(leftovers) != 0 {
				t.Errorf("staging left behind: %v", leftovers)
			}
		})
	}
}

func TestDownloadHost(t *testing.T) {
	tests := []struct {
		name   string
		rawURL string
		want   string
	}{
		{name: "google drive", rawURL: "https://drive.google.com/file/d/x", want: hostGoogleDrive},
		{name: "mediafire", rawURL: "https://www.mediafire.com/file/x", want: hostMediaFire},
		{name: "dropbox", rawURL: "https://www.dropbox.com/s/x/y?dl=0", want: hostDropbox},
		{name: "mega", rawURL: "https://mega.nz/file/x", want: hostMega},
		{name: "mega legacy", rawURL: "https://mega.co.nz/#!x!y", want: hostMega},
		{name: "host in query", rawURL: "https://x.example/?mega.nz"},
		{name: "host in path", rawURL: "https://evil.example/drive.google.com"},
		{name: "lookalike host", rawURL: "https://notmega.nz/file"},
		{name: "invalid url", rawURL: "::not a url"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := downloadHost(tt.rawURL); got != tt.want {
				t.Errorf("downloadHost(%q) = %q, want %q", tt.rawURL, got, tt.want)
			}
		})
	}
}

// Both share-link forms RhythmVerse and users hand out serve the file with dl=1; rlkey must survive.
func TestDropboxDirectURL(t *testing.T) {
	tests := []struct {
		shareURL, wantURL, wantName string
	}{
		{
			shareURL: "https://www.dropbox.com/s/340z4nfilbl6vcx/Oliver%20Tree%20-%20Miracle%20Man_rb3con?dl=0",
			wantURL:  "https://www.dropbox.com/s/340z4nfilbl6vcx/Oliver%20Tree%20-%20Miracle%20Man_rb3con?dl=1",
			wantName: "Oliver Tree - Miracle Man_rb3con",
		},
		{
			shareURL: "https://www.dropbox.com/scl/fi/g6k6/Miracle-Man_rb3con?rlkey=2a5m&e=2&dl=0",
			wantURL:  "https://www.dropbox.com/scl/fi/g6k6/Miracle-Man_rb3con?dl=1&e=2&rlkey=2a5m",
			wantName: "Miracle-Man_rb3con",
		},
	}

	for _, tt := range tests {
		t.Run(tt.wantName, func(t *testing.T) {
			gotURL, gotName, err := dropboxDirectURL(tt.shareURL)
			if err != nil || gotURL != tt.wantURL || gotName != tt.wantName {
				t.Fatalf("dropboxDirectURL = %q, %q, %v; want %q, %q", gotURL, gotName, err, tt.wantURL, tt.wantName)
			}
		})
	}
}

func TestHostMatches(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://mega.nz/file/abc", true},
		{"https://www.MEGA.nz/file/abc", true},
		{"https://notmega.nz/file", false},
		{"https://evil.com/?u=mega.nz", false},
		{"::not a url", false},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			if got := hostMatches(tt.url, hostMega); got != tt.want {
				t.Errorf("hostMatches(%q) = %v, want %v", tt.url, got, tt.want)
			}
		})
	}
}
