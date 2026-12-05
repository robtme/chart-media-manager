package model

import "testing"

func TestSongKey(t *testing.T) {
	tests := []struct {
		name    string
		artist  string
		song    string
		charter string
		want    string
	}{
		{name: "normalizes each part", artist: "The Beatles", song: "Let It Be!", charter: "Harmonix", want: "beatles|letitbe|harmonix"},
		{name: "empty charter", artist: "AC/DC", song: "TNT", want: "acdc|tnt|"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SongKey(tt.artist, tt.song, tt.charter); got != tt.want {
				t.Errorf("SongKey() = %q, want %q", got, tt.want)
			}
		})
	}
}
