// Package chorus searches Chorus Encore (enchor.us) for Clone Hero charts.
package chorus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// NoteCount names an instrument and difficulty a chart has notes for.
type NoteCount struct {
	Instrument string `json:"instrument"`
	Difficulty string `json:"difficulty"`
}

// NotesData represents the notes data of a song.
type NotesData struct {
	NoteCounts  []NoteCount `json:"noteCounts"`
	TrackHashes []TrackHash `json:"trackHashes"`
}

// SearchRequest represents a Chorus search request.
type SearchRequest struct {
	Album      SearchValue `json:"album"`
	Artist     SearchValue `json:"artist"`
	Charter    SearchValue `json:"charter"`
	Difficulty string      `json:"difficulty,omitempty"`
	Genre      SearchValue `json:"genre"`
	Instrument string      `json:"instrument,omitempty"`
	Name       SearchValue `json:"name"`
	Page       int         `json:"page,omitempty"`
	Search     string      `json:"search,omitempty"`
	Source     string      `json:"source,omitempty"`
	Year       SearchValue `json:"year"`
}

// SearchResponse represents a Chorus search response.
type SearchResponse struct {
	Data  []*Song `json:"data"`
	Found int     `json:"found"`
}

// SearchValue represents a search value with options. Exclude is never set, but the API expects it.
type SearchValue struct {
	Value   string `json:"value"`
	Exact   bool   `json:"exact"`
	Exclude bool   `json:"exclude"`
}

// Song represents a song on Chorus.
type Song struct {
	Album string `json:"album"`
	// AlbumArtMD5 names the chart's album art on the files host; empty when it has none.
	AlbumArtMD5 string `json:"albumArtMd5"`
	Artist      string `json:"artist"`
	Charter     string `json:"charter"`
	ChartID     int    `json:"chartId"`
	// DriveFileID is the charter's own copy on Google Drive; DriveChartIsPack marks one shared with other
	// charts (a pack), which isn't worth downloading for one song.
	DriveChartIsPack bool   `json:"driveChartIsPack"`
	DriveFileID      string `json:"driveFileId"`
	MD5              string `json:"md5"`
	// ModifiedTime is when the chart was last uploaded, as RFC 3339.
	ModifiedTime string    `json:"modifiedTime"`
	Name         string    `json:"name"`
	NotesData    NotesData `json:"notesData"`
	Ordering     int       `json:"ordering"`
	SongLength   int       `json:"song_length"` // SongLength is in milliseconds.
}

// AlbumArtURL returns the song's album art, or "" when it has none.
func (s *Song) AlbumArtURL() string {
	if s.AlbumArtMD5 == "" {
		return ""
	}

	return "https://files.enchor.us/" + s.AlbumArtMD5 + ".jpg"
}

// DriveURL returns the charter's own Google Drive copy, or "" when it's in a pack or unknown.
func (s *Song) DriveURL() string {
	if s.DriveFileID == "" || s.DriveChartIsPack {
		return ""
	}

	return "https://drive.google.com/file/d/" + s.DriveFileID
}

// TrackHash is a hash of one instrument difficulty's notes; difficulties with equal hashes chart the
// same notes. Tracks without notes aren't listed.
type TrackHash struct {
	Instrument string `json:"instrument"`
	Difficulty string `json:"difficulty"`
	Hash       string `json:"hash"`
}

// MirrorURL is Chorus's own copy of the chart with the given MD5.
func MirrorURL(md5 string) string {
	return "https://files.enchor.us/" + md5 + ".sng"
}

// Search performs a search on Chorus. Songs repeated within the response are dropped.
func Search(ctx context.Context, client *http.Client, request SearchRequest) (*SearchResponse, error) {
	jsonData, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	apiURL := "https://api.enchor.us/search"
	if request.Search == "" {
		apiURL = "https://api.enchor.us/search/advanced"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	body, err := httpclient.Do(client, req)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	var response SearchResponse
	if err = json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	seen := make(map[int]bool)
	uniqueData := make([]*Song, 0, len(response.Data))

	for _, song := range response.Data {
		if song == nil {
			continue
		}

		if song.Ordering != 0 {
			if seen[song.Ordering] {
				continue
			}

			seen[song.Ordering] = true
		}

		uniqueData = append(uniqueData, song)
	}

	response.Data = uniqueData

	return &response, nil
}
