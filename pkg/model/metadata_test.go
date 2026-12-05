package model

import "testing"

func TestNormalizeMetadata(t *testing.T) {
	tests := map[string]string{
		"The Beatles":               "beatles",
		"Motörhead":                 "motorhead",
		"<color=#f00>Red</color> X": "redx",
		"AC/DC":                     "acdc",
		"うっせぇわ":                     "うっせぇわ",
		"踊":                         "踊",
		"Song #1, Live!":            "song1live",
		"A\u00f1o":                  "ano", // NFC.
		"An\u0303o":                 "ano", // NFD.
		"\u00c7a va":                "cava",
		"\u30ac":                    "\u30ac",
		"\u0439":                    "\u0439",
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			if got := NormalizeMetadata(in); got != want {
				t.Errorf("NormalizeMetadata(%q) = %q, want %q", in, got, want)
			}
		})
	}

	if NormalizeMetadata("\u30ac") == NormalizeMetadata("\u30ab") || NormalizeMetadata("\u0439") == NormalizeMetadata("\u0438") {
		t.Error("marked non-Latin letters normalize to their base letters")
	}

	if NormalizeMetadata("うっせぇわ") == NormalizeMetadata("踊") {
		t.Error("different non-Latin titles normalize to the same value")
	}
}

func TestStripAccents(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "latin accent", in: "Motörhead", want: "Motorhead"},
		{name: "decomposed accent", in: "An\u0303o", want: "Ano"},
		{name: "kana mark stays", in: "\u30ac", want: "\u30ac"},
		{name: "cyrillic mark stays", in: "\u0439", want: "\u0439"},
		{name: "plain text", in: "Song 1", want: "Song 1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripAccents(tt.in); got != tt.want {
				t.Errorf("StripAccents(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
