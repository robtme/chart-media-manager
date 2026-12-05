package youtube

import (
	"fmt"
	"slices"
	"testing"
)

func TestDecode(t *testing.T) {
	const (
		wrap  = `<script>initialData.push({path: '\/browse', params: JSON.parse('{}'), data: '%s'});</script>`
		track = `{\x22musicResponsiveListItemRenderer\x22:{\x22flexColumns\x22:[` +
			`{\x22musicResponsiveListItemFlexColumnRenderer\x22:{\x22text\x22:{\x22runs\x22:[{\x22text\x22:\x22%s\x22}]}}},` +
			`{\x22musicResponsiveListItemFlexColumnRenderer\x22:{\x22text\x22:{\x22runs\x22:%s}}}]}}`
		shelf = `{\x22contents\x22:{\x22twoColumnBrowseResultsRenderer\x22:{\x22secondaryContents\x22:{\x22sectionListRenderer\x22:` +
			`{\x22contents\x22:[{\x22musicPlaylistShelfRenderer\x22:{\x22contents\x22:[%s]}}]}}}}}`
	)

	tests := []struct {
		name    string
		page    string
		want    []string
		wantErr bool
	}{
		{
			name: "tracks",
			page: fmt.Sprintf(wrap, fmt.Sprintf(shelf, fmt.Sprintf(track, "Be Her", `[{\x22text\x22:\x22Ella Langley\x22}]`)+","+
				fmt.Sprintf(track, "Phone, Keys, Wallet", `[{\x22text\x22:\x22Lainey Wilson\x22},{\x22text\x22:\x22 & \x22},{\x22text\x22:\x22John Mayer\x22}]`)+","+
				fmt.Sprintf(track, "Unavailable", `[]`)+","+
				fmt.Sprintf(track, "September", `[{\x22text\x22:\x22Earth, Wind \x26 Fire\x22}]`))),
			want: []string{"Ella Langley", "Lainey Wilson", "Earth, Wind & Fire"},
		},
		{name: "no data", page: `<html></html>`, wantErr: true},
		{name: "empty playlist", page: fmt.Sprintf(wrap, fmt.Sprintf(shelf, "")), wantErr: true},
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
		"https://music.youtube.com/playlist?list=RDCLAK5uy_lJ8xZWiZj2GCw7MArjakb6b0zfvqwldps",
		"https://www.youtube.com/playlist?list=RDCLAK5uy_lJ8xZWiZj2GCw7MArjakb6b0zfvqwldps&si=abc",
		"https://www.youtube.com/watch?v=abc&list=RDCLAK5uy_lJ8xZWiZj2GCw7MArjakb6b0zfvqwldps",
	} {
		t.Run(link, func(t *testing.T) {
			if match := linkPattern.FindStringSubmatch(link); match == nil || match[1] != "RDCLAK5uy_lJ8xZWiZj2GCw7MArjakb6b0zfvqwldps" {
				t.Errorf("%s: match = %v", link, match)
			}
		})
	}
}

func TestUnescapeJS(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "hex", in: `\x22a\x26b\x22`, want: `"a&b"`},
		{name: "unicode", in: `caf\u00e9 \xe9`, want: "café é"},
		{name: "control", in: `a\nb\tc`, want: "a\nb\tc"},
		{name: "literal", in: `\/browse \\x22 \'`, want: `/browse \x22 '`},
		{name: "trailing backslash", in: `a\`, want: `a\`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := unescapeJS(tt.in); got != tt.want {
				t.Fatalf("unescapeJS(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}
