// Package lastfm samples the artists in a Last.fm user's library, to search for their charts.
package lastfm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// librarySamples is how many library station playlists to merge; each holds ~35 random tracks.
const librarySamples = 3

// stationResponse is a Last.fm radio station's playlist.
type stationResponse struct {
	Playlist []struct {
		Artists []struct {
			Name string `json:"_name"`
		} `json:"artists"`
	} `json:"playlist"`
}

// LibraryArtists samples the artists in user's library through the website's library radio station,
// one per track, so an artist can repeat.
// It's the one source needing no API key: the profile pages sit behind a JavaScript bot challenge.
// The endpoint is undocumented and returns a random sample, not a ranking; the keyed API ranks if needed.
func LibraryArtists(ctx context.Context, client *http.Client, user string) ([]string, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		return nil, errors.New("enter a Last.fm username")
	}

	stationURL := "https://www.last.fm/player/station/user/" + url.PathEscape(user) + "/library"

	var artists []string

	for range librarySamples {
		body, err := httpclient.Get(ctx, client, stationURL)
		if err != nil {
			// An unknown user answers with a 500 HTML page.
			return nil, fmt.Errorf("read %s's library (check the username): %w", user, err)
		}

		sample, err := decode(body)
		if err != nil {
			return nil, err
		}

		artists = append(artists, sample...)
	}

	return artists, nil
}

// decode returns the lead artist of each track in a station playlist.
func decode(body []byte) ([]string, error) {
	var station stationResponse
	if err := json.Unmarshal(body, &station); err != nil {
		return nil, fmt.Errorf("decode station: %w", err)
	}

	artists := make([]string, 0, len(station.Playlist))

	for _, track := range station.Playlist {
		if len(track.Artists) > 0 {
			artists = append(artists, track.Artists[0].Name)
		}
	}

	return artists, nil
}
