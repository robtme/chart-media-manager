// Package deezer searches Deezer for song previews, a fallback for songs iTunes only carries alternate
// versions of (e.g. instrumental editions).
package deezer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// searchLimit matches the iTunes lookup, leaving room to skip covers and alternate versions.
const searchLimit = 25

// Track is a search result with a 30 second preview. The preview CDN allows CORS, so the UI fetches it
// directly; only the search API lacks CORS headers, which is why it goes through Go.
type Track struct {
	Album      string `json:"album"`
	Artist     string `json:"artist"`
	PreviewURL string `json:"previewURL"`
	Title      string `json:"title"`
}

// searchResponse is the subset of Deezer's search API response that previews need. Failures such as
// an exceeded quota come back as Error with a 200 status.
type searchResponse struct {
	Error *struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error"`
	Data []struct {
		Album struct {
			Title string `json:"title"`
		} `json:"album"`
		Artist struct {
			Name string `json:"name"`
		} `json:"artist"`
		Preview string `json:"preview"`
		Title   string `json:"title"`
	} `json:"data"`
}

// Search returns tracks matching term that have a preview. The API needs no key.
func Search(ctx context.Context, client *http.Client, term string) ([]Track, error) {
	query := url.Values{"limit": {strconv.Itoa(searchLimit)}, "q": {term}}

	body, err := httpclient.Get(ctx, client, "https://api.deezer.com/search?"+query.Encode())
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return decode(body)
}

// decode flattens a search response, dropping tracks without a preview.
func decode(body []byte) ([]Track, error) {
	var response searchResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if response.Error != nil {
		return nil, fmt.Errorf("api error %d: %s", response.Error.Code, response.Error.Message)
	}

	tracks := make([]Track, 0, len(response.Data))

	for _, result := range response.Data {
		if result.Preview != "" {
			tracks = append(tracks, Track{
				Album:      result.Album.Title,
				Artist:     result.Artist.Name,
				PreviewURL: result.Preview,
				Title:      result.Title,
			})
		}
	}

	return tracks, nil
}
