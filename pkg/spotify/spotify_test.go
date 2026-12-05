package spotify

import (
	"fmt"
	"slices"
	"testing"
)

func TestDecode(t *testing.T) {
	const wrap = `<script id="__NEXT_DATA__" type="application/json">%s</script>`

	tests := []struct {
		name    string
		page    string
		want    []string
		wantErr bool
	}{
		{
			name: "tracks",
			page: fmt.Sprintf(wrap, `{"props":{"pageProps":{"state":{"data":{"entity":{"trackList":[`+
				`{"title":"Under Pressure","subtitle":"Queen,\u00a0David Bowie"},{"title":"September","subtitle":"Earth, Wind & Fire"},`+
				`{"title":"Bohemian Rhapsody","subtitle":"Queen"},{"title":"Zombie","subtitle":"the Cranberries"}]}}}}}}`),
			want: []string{"Queen", "Earth, Wind & Fire", "Queen", "the Cranberries"},
		},
		{name: "missing playlist", page: fmt.Sprintf(wrap, `{"props":{}}`), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			artists, err := decode([]byte(tt.page))
			if (err != nil) != tt.wantErr || !slices.Equal(artists, tt.want) {
				t.Fatalf("decode = %v, %v; want %v, error %v", artists, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestLinkPattern(t *testing.T) {
	for _, link := range []string{
		"https://open.spotify.com/playlist/37i9dQZF1DX4UtSsGT1Sbe?si=abc",
		"https://open.spotify.com/intl-de/playlist/37i9dQZF1DX4UtSsGT1Sbe",
		"spotify:playlist:37i9dQZF1DX4UtSsGT1Sbe",
	} {
		t.Run(link, func(t *testing.T) {
			if match := linkPattern.FindStringSubmatch(link); match == nil || match[1] != "37i9dQZF1DX4UtSsGT1Sbe" {
				t.Errorf("%s: match = %v", link, match)
			}
		})
	}
}
