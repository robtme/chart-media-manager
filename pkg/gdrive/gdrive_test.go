package gdrive

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadWithConfirm(t *testing.T) {
	t.Run("confirm link", func(t *testing.T) {
		callCount := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount++
			if callCount == 1 {
				// Simulate virus warning page.
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, `<html><body><a href="/uc?export=download&confirm=token123&id=fileId">Download anyway</a></body></html>`)

				return
			}

			// Second call should have confirm=token123.
			confirm := r.URL.Query().Get("confirm")
			if confirm != "token123" {
				t.Errorf("confirm = %s, want token123", confirm)
				w.WriteHeader(http.StatusBadRequest)

				return
			}

			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "success content")
		}))
		defer server.Close()

		client := server.Client()
		client.Jar, _ = cookiejar.New(nil)

		body, _, err := download(t, client, server.URL)
		if err != nil {
			t.Fatalf("downloadWithConfirm failed: %v", err)
		}

		if body != "success content" {
			t.Errorf("downloadWithConfirm body = %q, want %q", body, "success content")
		}

		if callCount != 2 {
			t.Errorf("calls = %d, want 2", callCount)
		}
	})

	// Drive's current warning page is a form whose hidden fields, not a confirm= link, carry the token.
	t.Run("form", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/download" {
				fmt.Fprint(w, `<html><body><form id="download-form" action="/download" method="get">`+
					`<input type="submit" id="uc-download-link" value="Download anyway">`+
					`<input type="hidden" name="id" value="fileId"><input type="hidden" name="confirm" value="t">`+
					`<input type="hidden" name="uuid" value="abc-123"></form></body></html>`)

				return
			}

			if q := r.URL.Query(); q.Get("id") != "fileId" || q.Get("confirm") != "t" || q.Get("uuid") != "abc-123" {
				t.Errorf("form submitted as %s", r.URL.RawQuery)
			}

			fmt.Fprint(w, "success content")
		}))
		defer server.Close()

		body, _, err := download(t, server.Client(), server.URL+"/uc?id=fileId")
		if err != nil || body != "success content" {
			t.Fatalf("downloadWithConfirm = %q, %v", body, err)
		}
	})

	// An HTML file in a song folder is served as an attachment and mustn't be mistaken for a warning page.
	t.Run("html attachment", func(t *testing.T) {
		const page = "<html><body>readme</body></html>"

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Disposition", `attachment; filename="readme.html"`)
			fmt.Fprint(w, page)
		}))
		defer server.Close()

		body, isHTML, err := download(t, server.Client(), server.URL)
		if err != nil || body != page || !isHTML {
			t.Fatalf("downloadWithConfirm = %q, %v, %v", body, isHTML, err)
		}
	})
}

func TestConfirmTokenPattern(t *testing.T) {
	tests := []struct {
		body []byte
		name string
		want string
	}{
		{name: "query string", body: []byte(`confirm=token123&id=123`), want: "token123"},
		{name: "HTML-escaped link", body: []byte(`href="/uc?export=download&amp;confirm=ABC_123-def&amp;id=123"`), want: "ABC_123-def"},
		{name: "no token", body: []byte(`no token here`), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			if m := confirmTokenPattern.FindSubmatch(tt.body); m != nil {
				got = string(m[1])
			}

			if got != tt.want {
				t.Errorf("confirmTokenPattern on %q = %v, want %v", string(tt.body), got, tt.want)
			}
		})
	}
}

// folderView renders a folder the way Drive's embedded folder view lists it; each item is "id|link|name".
func folderView(items ...string) string {
	var b strings.Builder

	for _, item := range items {
		parts := strings.SplitN(item, "|", 3)
		id, link, name := parts[0], parts[1], parts[2]
		fmt.Fprintf(&b, `<div class="flip-entry" id="entry-%s" tabindex="0"><a href="%s" target="_blank"><div class="flip-entry-info"><div class="flip-entry-title">%s</div></div></a></div>`, id, link, name)
	}

	return b.String()
}

// driveServer stands in for drive.google.com: client rewrites every request to it.
func driveServer(t *testing.T, handler http.HandlerFunc) *http.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	target, _ := url.Parse(server.URL)

	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme, r.URL.Host = target.Scheme, target.Host

		return http.DefaultTransport.RoundTrip(r)
	})}
}

func TestWalkFolder(t *testing.T) {
	const (
		file1 = "f1|https://drive.google.com/file/d/f1/view|song.ogg"
		file2 = "f2|https://drive.google.com/file/d/f2/view|song.ogg"
	)

	tests := []struct {
		fileStatus int
		items      []string
		name       string
		wantErr    string
	}{
		// A folder file that can't be downloaded fails the download, or the song arrives with missing stems.
		{name: "file fails", items: []string{file1}, fileStatus: http.StatusInternalServerError, wantErr: "song.ogg"},
		// A repeated name would overwrite the earlier file.
		{name: "duplicate name", items: []string{file1, file2}, fileStatus: http.StatusOK, wantErr: "duplicate name song.ogg"},
		{name: "partial content", items: []string{file1}, fileStatus: http.StatusPartialContent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := driveServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/embeddedfolderview" {
					fmt.Fprint(w, folderView(tt.items...))

					return
				}

				w.WriteHeader(tt.fileStatus)
				fmt.Fprint(w, "OggS")
			})

			err := walkFolder(context.Background(), client, "folder", t.TempDir(), "", map[string]bool{})
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("walkFolder: %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("walkFolder = %v, want %q", err, tt.wantErr)
			}
		})
	}

	// Subfolders are walked, a README Doc beside the song is skipped, and a "/" in a name can't add a
	// directory level.
	t.Run("tree", func(t *testing.T) {
		client := driveServer(t, func(w http.ResponseWriter, r *http.Request) {
			switch id := r.URL.Query().Get("id"); {
			case r.URL.Path == "/embeddedfolderview" && id == "root":
				fmt.Fprint(w, folderView(
					"doc|https://docs.google.com/document/d/doc/edit|README",
					"sub|https://drive.google.com/drive/folders/sub|Artist - Song",
					"f2|https://drive.google.com/file/d/f2/view|AC/DC.txt",
				))
			case r.URL.Path == "/embeddedfolderview" && id == "sub":
				fmt.Fprint(w, folderView("f1|https://drive.google.com/file/d/f1/view|song.ogg"))
			case id == "f1":
				fmt.Fprint(w, "OggS")
			case id == "f2":
				fmt.Fprint(w, "notes")
			default:
				w.WriteHeader(http.StatusInternalServerError)
			}
		})

		root := t.TempDir()
		if err := walkFolder(context.Background(), client, "root", root, "", map[string]bool{}); err != nil {
			t.Fatalf("walkFolder: %v", err)
		}

		var names []string

		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, _ error) error {
			if !d.IsDir() {
				rel, _ := filepath.Rel(root, p)
				names = append(names, filepath.ToSlash(rel))
			}

			return nil
		})

		if strings.Join(names, ",") != "AC_DC.txt,Artist - Song/song.ogg" {
			t.Fatalf("files = %v, want AC_DC.txt and Artist - Song/song.ogg", names)
		}
	})
}

func TestDownload(t *testing.T) {
	client := driveServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/embeddedfolderview":
			fmt.Fprint(w, folderView("f1|https://drive.google.com/file/d/f1/view|song.ini"))
		case r.URL.Query().Get("id") == "f1":
			fmt.Fprint(w, "[song]")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	tests := []struct {
		link string
		name string
		want string
	}{
		{name: "a file is saved under the given name", link: "https://drive.google.com/file/d/f1/view", want: "My Song"},
		{name: "a folder's files keep their names", link: "https://drive.google.com/drive/folders/folder", want: "song.ini"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			if err := Download(context.Background(), client, tt.link, dir, "My Song"); err != nil {
				t.Fatalf("Download: %v", err)
			}

			if data, err := os.ReadFile(filepath.Join(dir, tt.want)); err != nil || string(data) != "[song]" {
				t.Errorf("%s = %q, %v, want the downloaded file", tt.want, data, err)
			}

			// The confirmation cookies stay on Download's own copy.
			if client.Jar != nil {
				t.Error("the caller's client gained a cookie jar")
			}
		})
	}
}

func TestDownloadFile(t *testing.T) {
	// An open?id= link can name a folder; the file download 404s, so it's listed as one instead.
	t.Run("folder ID", func(t *testing.T) {
		client := driveServer(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/embeddedfolderview":
				fmt.Fprint(w, folderView("f1|https://drive.google.com/file/d/f1/view|song.ini"))
			case r.URL.Query().Get("id") == "f1":
				fmt.Fprint(w, "[song]")
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		})

		if _, err := downloadFile(context.Background(), client, "folder", filepath.Join(t.TempDir(), "f")); !errors.Is(err, errNotFound) {
			t.Fatalf("downloadFile(folder) = %v, want errNotFound", err)
		}

		if err := walkFolder(context.Background(), client, "folder", t.TempDir(), "", map[string]bool{}); err != nil {
			t.Fatalf("walkFolder: %v", err)
		}
	})

	t.Run("quota exceeded", func(t *testing.T) {
		client := driveServer(t, func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, `<html><head><title>Google Drive - Quota exceeded</title></head><body>Too many users</body></html>`)
		})

		if _, err := downloadFile(context.Background(), client, "f1", filepath.Join(t.TempDir(), "f")); !errors.Is(err, errQuotaExceeded) {
			t.Fatalf("downloadFile = %v, want errQuotaExceeded", err)
		}
	})
}

// download runs downloadWithConfirm into a temp file and returns what it wrote and whether it's HTML.
func download(t *testing.T, client *http.Client, downloadURL string) (string, bool, error) {
	t.Helper()

	dest := filepath.Join(t.TempDir(), "download")

	isHTML, err := downloadWithConfirm(context.Background(), client, downloadURL, dest, 0)
	body, _ := os.ReadFile(dest)

	return string(body), isHTML, err
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
