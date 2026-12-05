package model

import (
	"slices"
	"testing"
)

func TestUniqueArtists(t *testing.T) {
	tests := []struct {
		name    string
		artists []string
		want    []string
	}{
		{name: "empty", want: []string{}},
		{name: "sorted without case", artists: []string{"b", "A", "c"}, want: []string{"A", "b", "c"}},
		{name: "repeats and blanks dropped", artists: []string{"Muse", "", "muse", "MUSE!"}, want: []string{"Muse"}},
		{name: "punctuation-only names stay apart", artists: []string{"?", "!!!"}, want: []string{"!!!", "?"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := UniqueArtists(tt.artists); !slices.Equal(got, tt.want) {
				t.Errorf("UniqueArtists() = %v, want %v", got, tt.want)
			}
		})
	}
}
