package lastfm

import (
	"slices"
	"testing"
)

func TestDecode(t *testing.T) {
	body := `{"playlist":[{"_name":"YYZ","artists":[{"_name":"Rush"},{"_name":"Guest"}]},{"_name":"Untitled","artists":[]}]}`

	artists, err := decode([]byte(body))
	if err != nil || !slices.Equal(artists, []string{"Rush"}) {
		t.Fatalf("artists = %v, %v; want [Rush]", artists, err)
	}
}
