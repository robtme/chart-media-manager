// Package youtube reads the artists of a public YouTube Music playlist, to search for their charts.
package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// artistColumn is the index of the column that credits a track's artists.
const artistColumn = 1

var (
	// browseDataPattern finds the script argument holding the playlist, a JavaScript string literal of JSON.
	browseDataPattern = regexp.MustCompile(`initialData\.push\(\{path: '\\/browse', params: .*?, data: '(.*?)'\}\);`)
	// linkPattern matches the list parameter of youtube.com and music.youtube.com playlist links.
	linkPattern = regexp.MustCompile(`[?&]list=([A-Za-z0-9_-]+)`)
)

// playlistPage is the part of the page's data listing the playlist's tracks.
type playlistPage struct {
	Contents struct {
		TwoColumnBrowseResultsRenderer struct {
			SecondaryContents struct {
				SectionListRenderer struct {
					Contents []struct {
						MusicPlaylistShelfRenderer *struct {
							Contents []struct {
								MusicResponsiveListItemRenderer struct {
									FlexColumns []struct {
										MusicResponsiveListItemFlexColumnRenderer struct {
											Text struct {
												Runs []struct {
													Text string `json:"text"`
												} `json:"runs"`
											} `json:"text"`
										} `json:"musicResponsiveListItemFlexColumnRenderer"`
									} `json:"flexColumns"`
								} `json:"musicResponsiveListItemRenderer"`
							} `json:"contents"`
						} `json:"musicPlaylistShelfRenderer"`
					} `json:"contents"`
				} `json:"sectionListRenderer"`
			} `json:"secondaryContents"`
		} `json:"twoColumnBrowseResultsRenderer"`
	} `json:"contents"`
}

// PlaylistArtists returns the lead artist of each track in the playlist link points to, so an artist
// can repeat. The Data API needs a key, so this reads the public YouTube Music page instead, which
// needs no account. Unofficial page data, limited to the tracks the page lists first; breaks if YouTube
// reshapes the page. The page is only served to browser user agents.
func PlaylistArtists(ctx context.Context, client *http.Client, link string) ([]string, error) {
	match := linkPattern.FindStringSubmatch(link)
	if match == nil {
		return nil, errors.New("not a YouTube playlist link")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://music.youtube.com/playlist?list="+match[1], http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("User-Agent", httpclient.BrowserUserAgent)

	body, err := httpclient.Do(client, req)
	if err != nil {
		return nil, fmt.Errorf("fetch playlist page: %w", err)
	}

	return decode(body)
}

// decode returns the artists of the playlist in a page.
func decode(body []byte) ([]string, error) {
	data := browseDataPattern.FindSubmatch(body)
	if data == nil {
		return nil, errors.New("page has no track data; is the playlist public?")
	}

	var page playlistPage
	if err := json.Unmarshal([]byte(unescapeJS(string(data[1]))), &page); err != nil {
		return nil, fmt.Errorf("decode page: %w", err)
	}

	var artists []string

	for _, section := range page.Contents.TwoColumnBrowseResultsRenderer.SecondaryContents.SectionListRenderer.Contents {
		if section.MusicPlaylistShelfRenderer == nil {
			continue
		}

		for _, item := range section.MusicPlaylistShelfRenderer.Contents {
			columns := item.MusicResponsiveListItemRenderer.FlexColumns
			if len(columns) <= artistColumn {
				continue
			}

			// The first run is the lead artist; later runs are the separators and the other artists.
			runs := columns[artistColumn].MusicResponsiveListItemFlexColumnRenderer.Text.Runs
			if len(runs) == 0 || runs[0].Text == "" {
				continue
			}

			artists = append(artists, runs[0].Text)
		}
	}

	if len(artists) == 0 {
		return nil, errors.New("playlist has no tracks; is it public?")
	}

	return artists, nil
}

// unescapeJS decodes the escapes of a single-quoted JavaScript string literal's body.
func unescapeJS(s string) string {
	var b strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])

			continue
		}

		i++

		digits := 0

		switch s[i] {
		case 'x':
			digits = 2
		case 'u':
			digits = 4
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		default:
			b.WriteByte(s[i])
		}

		if digits == 0 || i+digits >= len(s) {
			continue
		}

		if code, err := strconv.ParseUint(s[i+1:i+1+digits], 16, 32); err == nil {
			b.WriteRune(rune(code)) //nolint:gosec // At most four hex digits.
			i += digits
		}
	}

	return b.String()
}
