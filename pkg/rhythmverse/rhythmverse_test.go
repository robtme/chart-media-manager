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
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "path made absolute", in: "/download/file/123", want: "https://rhythmverse.co/download/file/123"},
		{name: "absolute", in: "https://example.com/a.zip", want: "https://example.com/a.zip"},
		{name: "own host", in: "https://rhythmverse.co/a.rb", want: "https://rhythmverse.co/a.rb"},
		{name: "repeated", in: "https://a.example/x" + "https://a.example/x", want: "https://a.example/x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CleanURL(tt.in); got != tt.want {
				t.Errorf("CleanURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFirstURL(t *testing.T) {
	const folder = "https://drive.google.com/drive/folders/1pjRsE1pNDOdjSQ9DWY5reFv4bysegK_e"

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "single", in: folder, want: folder},
		{name: "relative path", in: "/download/file/123", want: "/download/file/123"},
		{name: "padded", in: "  " + folder + " ", want: folder},
		{name: "repeated back to back", in: folder + folder + folder, want: folder},
		{name: "repeated short", in: "https://a.example/x" + "https://a.example/x", want: "https://a.example/x"},
		{name: "repeated with space", in: folder + " " + folder, want: folder},
		{name: "repeated with newline", in: folder + "\n" + folder, want: folder},
		// A URL inside a URL is legitimate, not a repeat.
		{name: "archive link", in: "https://web.archive.org/web/2021/https://host/file.zip", want: "https://web.archive.org/web/2021/https://host/file.zip"},
		{name: "redirect link", in: "https://l.example/out?u=https://drive.google.com/x", want: "https://l.example/out?u=https://drive.google.com/x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := firstURL(tt.in); got != tt.want {
				t.Errorf("firstURL(%q) = %q, want %q", tt.in, got, tt.want)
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
