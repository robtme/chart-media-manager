// Package rhythmverse searches RhythmVerse for songs and albums.
package rhythmverse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// Album represents a RhythmVerse album.
type Album struct {
	AlbumArt string      `json:"album_art"`
	Artist   AlbumArtist `json:"artist"`
	Slug     string      `json:"slug"`
	Title    string      `json:"title"`
}

// AlbumArtist represents the artist of a RhythmVerse album.
type AlbumArtist struct {
	Name string `json:"name"`
}

// AlbumData represents the data part of a RhythmVerse album search response.
type AlbumData struct {
	Albums []Album `json:"albums"`
}

// AlbumResponse represents a RhythmVerse album search response.
type AlbumResponse struct {
	Data AlbumData `json:"data"`
}

// Author represents the charter of a RhythmVerse song file.
type Author struct {
	Name string `json:"name"`
}

// SearchData represents the data part of a RhythmVerse search response.
type SearchData struct {
	Records SearchRecords `json:"records"`
	Songs   []Song        `json:"songs"`
}

// UnmarshalJSON unmarshals the data part of a RhythmVerse search response.
func (d *SearchData) UnmarshalJSON(data []byte) error {
	type Alias SearchData

	aux := &struct {
		*Alias

		Songs json.RawMessage `json:"songs"`
	}{
		Alias: (*Alias)(d),
	}

	if err := json.Unmarshal(data, &aux); err != nil {
		return fmt.Errorf("decode search data: %w", err)
	}

	if len(aux.Songs) == 0 {
		return nil
	}

	// RhythmVerse sends "songs": false instead of an empty array.
	var songs []Song
	if err := json.Unmarshal(aux.Songs, &songs); err == nil {
		d.Songs = songs

		return nil
	}

	var b bool
	if err := json.Unmarshal(aux.Songs, &b); err == nil {
		d.Songs = []Song{}

		return nil
	}

	return fmt.Errorf("unmarshal songs: could not unmarshal as array or boolean: %s", string(aux.Songs))
}

// SearchRecords represents the record stats of a RhythmVerse search response.
type SearchRecords struct {
	TotalFiltered int `json:"total_filtered"`
}

// SearchRequest represents a RhythmVerse search request.
type SearchRequest struct {
	Album      string `json:"album"` // Album is a RhythmVerse album slug.
	Artist     string `json:"artist"`
	Author     string `json:"author"`
	Instrument string `json:"instrument"`
	Page       int    `json:"page"`
	Records    int    `json:"records"`
	Text       string `json:"text"`
}

// SearchResponse represents a RhythmVerse search response.
type SearchResponse struct {
	Data SearchData `json:"data"`
}

// Song represents a RhythmVerse song and its file.
type Song struct {
	Data SongData `json:"data"`
	File SongFile `json:"file"`
}

// SongData represents the data of a RhythmVerse song.
type SongData struct {
	Album    string `json:"album"`
	AlbumArt string `json:"album_art"` // AlbumArt is a path on rhythmverse.co.
	Artist   string `json:"artist"`
	// RecordUpdated is when the song was last updated, in unix seconds.
	RecordUpdated int64  `json:"record_updated"`
	SongID        int    `json:"song_id"`
	SongLength    int    `json:"song_length"` // SongLength is in seconds.
	Title         string `json:"title"`
}

// AlbumArtURL returns the song's album art, or "" when it has none.
func (d *SongData) AlbumArtURL() string {
	if d.AlbumArt == "" {
		return ""
	}

	return "https://rhythmverse.co" + d.AlbumArt
}

// SongFile represents the file data of a RhythmVerse song.
type SongFile struct {
	Author       Author         `json:"author"`
	Difficulties map[string]any `json:"difficulties"`
	DownloadURL  string         `json:"download_url"`
	GameFormat   string         `json:"gameformat"`
}

// HostURL returns the link the charter gave, made absolute when it's a file RhythmVerse hosts itself.
func (f *SongFile) HostURL() string {
	return absoluteURL(f.DownloadURL)
}

// CleanURL returns a download link ready to fetch: the first when an uploader pasted the same one
// several times back to back, made absolute when it's a path on rhythmverse.co.
func CleanURL(link string) string {
	return absoluteURL(firstURL(link))
}

// Search performs a search on RhythmVerse. Entries with nothing to download are dropped.
func Search(ctx context.Context, client *http.Client, request SearchRequest) (*SearchResponse, error) {
	populatedFields := 0

	for _, field := range []string{request.Album, request.Artist, request.Author, request.Text} {
		if field != "" {
			populatedFields++
		}
	}

	// None lists the newest charts, which the list endpoint sorts by update date.
	if populatedFields > 1 {
		return nil, errors.New("at most one of text, artist, album, or author can be populated")
	}

	apiURL := "https://rhythmverse.co/api/all/songfiles/list"
	if request.Text != "" {
		apiURL = "https://rhythmverse.co/api/all/songfiles/search/live"
	}

	data := url.Values{}

	for key, value := range map[string]string{"album": request.Album, "artist": request.Artist, "author": request.Author} {
		if value != "" {
			data.Set(key, strings.ReplaceAll(strings.ToLower(value), " ", "-"))
		}
	}

	// Encode already sends spaces as "+", which is what RhythmVerse expects.
	if request.Text != "" {
		data.Set("text", request.Text)
	}

	if request.Instrument != "" {
		data.Set("instrument", request.Instrument)
	}

	data.Set("sort[0][sort_by]", "update_date")
	data.Set("sort[0][sort_order]", "DESC")
	data.Set("data_type", "full")
	data.Set("page", strconv.Itoa(request.Page))
	data.Set("records", strconv.Itoa(request.Records))

	var response SearchResponse
	if err := postForm(ctx, client, apiURL, data, &response); err != nil {
		return nil, err
	}

	// Some entries have no file, or link to the Xbox marketplace.
	response.Data.Songs = slices.DeleteFunc(response.Data.Songs, func(song Song) bool {
		return song.File.DownloadURL == "none" || strings.Contains(song.File.DownloadURL, "xbox.com")
	})

	for i := range response.Data.Songs {
		response.Data.Songs[i].File.DownloadURL = firstURL(response.Data.Songs[i].File.DownloadURL)
	}

	return &response, nil
}

// SearchAlbums searches for albums on RhythmVerse.
func SearchAlbums(ctx context.Context, client *http.Client, text string, records int) (*AlbumResponse, error) {
	data := url.Values{}
	data.Set("text", text)
	data.Set("records", strconv.Itoa(records))

	var response AlbumResponse
	if err := postForm(ctx, client, "https://rhythmverse.co/api/all/albums/search/live", data, &response); err != nil {
		return nil, err
	}

	// Album art arrives as a path on rhythmverse.co.
	for i := range response.Data.Albums {
		response.Data.Albums[i].AlbumArt = absoluteURL(response.Data.Albums[i].AlbumArt)
	}

	return &response, nil
}

// absoluteURL makes a RhythmVerse-relative link (a path on rhythmverse.co) absolute.
func absoluteURL(link string) string {
	if strings.HasPrefix(link, "/") {
		return "https://rhythmverse.co" + link
	}

	return link
}

// firstURL keeps only the first link when an uploader pasted the same one several times back to back,
// since the ID parsed from it would run into the next copy. Links that carry another URL (an archive.org
// snapshot, a redirect's ?u=https://...) are left whole.
func firstURL(raw string) string {
	raw = strings.TrimSpace(raw)

	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return raw
	}

	host, _, _ := strings.Cut(rest, "/")
	origin := scheme + "://" + host

	if i := strings.Index(raw[len(origin):], origin); host != "" && i >= 0 {
		return strings.TrimSpace(raw[:len(origin)+i])
	}

	return raw
}

// postForm posts data to apiURL and decodes the JSON response into response.
func postForm(ctx context.Context, client *http.Client, apiURL string, data url.Values, response any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	body, err := httpclient.Do(client, req)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}

	if err = json.Unmarshal(body, response); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	return nil
}
