package archive

import (
	"strings"
	"testing"
)

func TestSafeName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Artist", "Artist"},
		{"Artist: Name", "Artist Name"},
		{"Song?", "Song"},
		{"My / Path \\ Test", "My  Path  Test"},
		{"Motörhead", "Motorhead"},
		{"Café", "Cafe"},
		{"Beyonc\xe9", "Beyonc"},
		{"Seibin - ECiLA", "Seibin - ECiLA"},
		{"<tag> | *", "tag"},
		{"  Trim Test  ", "Trim Test"},
		{"\x00Illegal\x1F", "Illegal"},
		{"..", ""},
		{".", ""},
		{"Trailing dots...", "Trailing dots"},
		{".hidden", ".hidden"},
		{"CON", "CON_"},
		{"nul.txt", "nul_.txt"},
		{"Console", "Console"},
		{strings.Repeat("a", 300) + ".rb3", strings.Repeat("a", 196) + ".rb3"},
		{strings.Repeat("é", 150), strings.Repeat("e", 150)},
		{strings.Repeat("日", 100), strings.Repeat("日", 66)},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if result := SafeName(tt.input); result != tt.expected {
				t.Errorf("SafeName(%q) = %q, expected %q", tt.input, result, tt.expected)
			}
		})
	}
}
