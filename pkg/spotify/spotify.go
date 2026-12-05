// Package spotify reads the artists of a public Spotify playlist, to search for their charts.
package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// artistSeparator joins a track's credited artists. It's a comma and a no-break space, unlike the plain
// comma inside names such as "Earth, Wind & Fire".
const artistSeparator = ",\u00a0"

var (
	// linkPattern matches open.spotify.com playlist links (with or without a locale prefix) and spotify: URIs.
	linkPattern = regexp.MustCompile(`playlist[/:]([A-Za-z0-9]+)`)
	// nextDataPattern finds the page data the embed player renders from.
	nextDataPattern = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__" type="application/json">(.*?)</script>`)
)

// embedPage is the part of the embed page's data listing the playlist's tracks.
type embedPage struct {
	Props struct {
		PageProps struct {
			State struct {
				Data struct {
					Entity *struct {
						TrackList []struct {
							Subtitle string `json:"subtitle"`
						} `json:"trackList"`
					} `json:"entity"`
				} `json:"data"`
			} `json:"state"`
		} `json:"pageProps"`
	} `json:"props"`
}

// PlaylistArtists returns the lead artist of each track in the playlist link points to, so an artist
// can repeat. The Web API only lists playlists the signed-in user owns, so this reads the public embed
// player instead, which needs no account. Unofficial page data, capped at 100 tracks; breaks if Spotify
// reshapes the embed page.
func PlaylistArtists(ctx context.Context, client *http.Client, link string) ([]string, error) {
	match := linkPattern.FindStringSubmatch(link)
	if match == nil {
		return nil, errors.New("not a Spotify playlist link")
	}

	body, err := httpclient.Get(ctx, client, "https://open.spotify.com/embed/playlist/"+match[1])
	if err != nil {
		return nil, fmt.Errorf("fetch embed page: %w", err)
	}

	return decode(body)
}

// decode returns the artists of the playlist in an embed page.
func decode(body []byte) ([]string, error) {
	data := nextDataPattern.FindSubmatch(body)
	if data == nil {
		return nil, errors.New("embed page has no track data")
	}

	var page embedPage
	if err := json.Unmarshal(data[1], &page); err != nil {
		return nil, fmt.Errorf("decode embed page: %w", err)
	}

	entity := page.Props.PageProps.State.Data.Entity
	if entity == nil {
		return nil, errors.New("playlist not found; is it public?")
	}

	artists := make([]string, len(entity.TrackList))
	for i, track := range entity.TrackList {
		artists[i] = leadArtist(track.Subtitle)
	}

	return artists, nil
}

// leadArtist returns the first of a track's credited artists: chart sources credit only the lead.
func leadArtist(credits string) string {
	artist, _, _ := strings.Cut(credits, artistSeparator)

	return artist
}
