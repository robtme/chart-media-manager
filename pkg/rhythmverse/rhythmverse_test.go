package rhythmverse

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Search text is escaped in the form body, or "&" would split it into a new field.
func TestSearch(t *testing.T) {
	var form url.Values

	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		_ = r.ParseForm()
		form = r.PostForm

		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success","data":{"songs":[]}}`)), Header: http.Header{}}, nil
	})}

	_, _ = Search(context.Background(), client, SearchRequest{Text: "AC/DC & co + more=1%"})

	if got := form.Get("text"); got != "AC/DC & co + more=1%" {
		t.Fatalf("server saw text %q", got)
	}
}

func TestUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name      string
		json      string
		wantSongs int
	}{
		{
			name: "songs array",
			json: `{
		"status": "success",
		"data": {
			"records": {"total_available": 1, "total_filtered": 1, "returned": 1},
			"pagination": {"start": 0, "records": "25", "page": "1"},
			"songs": [{"data": {"song_id": 1}, "file": {"file_id": "abc"}}]
		}
	}`,
			wantSongs: 1,
		},
		{
			// RhythmVerse sends "songs": false instead of an empty array.
			name: "songs false",
			json: `{
		"status": "success",
		"data": {
			"records": {"total_available": 0, "total_filtered": 0, "returned": 0},
			"pagination": {"start": 0, "records": "25", "page": "1"},
			"songs": false
		}
	}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var resp SearchResponse
			if err := json.Unmarshal([]byte(tt.json), &resp); err != nil {
				t.Errorf("Failed to unmarshal: %v", err)
			}

			if len(resp.Data.Songs) != tt.wantSongs {
				t.Errorf("Expected %d songs, got %d", tt.wantSongs, len(resp.Data.Songs))
			}
		})
	}
}

func TestCleanURL(t *testing.T) {
	tests := map[string]string{
		"/download/file/123":                          "https://rhythmverse.co/download/file/123",
		"https://a.example/x" + "https://a.example/x": "https://a.example/x",
		"https://example.com/a.zip":                   "https://example.com/a.zip",
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			if got := CleanURL(in); got != want {
				t.Errorf("CleanURL(%q) = %q, want %q", in, got, want)
			}
		})
	}
}

func TestFirstURL(t *testing.T) {
	const folder = "https://drive.google.com/drive/folders/1pjRsE1pNDOdjSQ9DWY5reFv4bysegK_e"

	tests := map[string]string{
		folder + folder + folder: folder,
		"  " + folder + " ":      folder,
		folder:                   folder,
		folder + " " + folder:    folder,
		folder + "\n" + folder:   folder,
		"https://a.example/x" + "https://a.example/x": "https://a.example/x",
		// A URL inside a URL is legitimate, not a repeat.
		"https://web.archive.org/web/2021/https://host/file.zip": "https://web.archive.org/web/2021/https://host/file.zip",
		"https://l.example/out?u=https://drive.google.com/x":     "https://l.example/out?u=https://drive.google.com/x",
		"/download/file/123": "/download/file/123",
		"":                   "",
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			if got := firstURL(in); got != want {
				t.Errorf("firstURL(%q) = %q, want %q", in, got, want)
			}
		})
	}
}

func TestAbsoluteURL(t *testing.T) {
	tests := map[string]string{
		"/download/file/123":          "https://rhythmverse.co/download/file/123",
		"https://example.com/a.zip":   "https://example.com/a.zip",
		"https://rhythmverse.co/a.rb": "https://rhythmverse.co/a.rb",
		"":                            "",
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			if got := absoluteURL(in); got != want {
				t.Errorf("absoluteURL(%q) = %q, want %q", in, got, want)
			}
		})
	}
}

// Album art paths come back absolute.
func TestSearchAlbums(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		body := `{"status":"success","data":{"albums":[{"album_art":"/art/a.jpg"},{"album_art":""}]}}`

		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}

	response, err := SearchAlbums(context.Background(), client, "x", 2)
	if err != nil {
		t.Fatal(err)
	}

	if got := response.Data.Albums[0].AlbumArt; got != "https://rhythmverse.co/art/a.jpg" {
		t.Errorf("album art = %q", got)
	}

	if got := response.Data.Albums[1].AlbumArt; got != "" {
		t.Errorf("empty album art = %q", got)
	}
}
