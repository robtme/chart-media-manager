package model

import "testing"

func TestNormalizeMetadata(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "leading article", in: "The Beatles", want: "beatles"},
		{name: "diacritic", in: "Motörhead", want: "motorhead"},
		{name: "color tags", in: "<color=#f00>Red</color> X", want: "redx"},
		{name: "slash", in: "AC/DC", want: "acdc"},
		{name: "hiragana", in: "うっせぇわ", want: "うっせぇわ"},
		{name: "kanji", in: "踊", want: "踊"},
		{name: "punctuation", in: "Song #1, Live!", want: "song1live"},
		{name: "NFC", in: "A\u00f1o", want: "ano"},
		{name: "NFD", in: "An\u0303o", want: "ano"},
		{name: "cedilla", in: "\u00c7a va", want: "cava"},
		{name: "katakana mark", in: "\u30ac", want: "\u30ac"},
		{name: "cyrillic mark", in: "\u0439", want: "\u0439"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeMetadata(tt.in); got != tt.want {
				t.Errorf("NormalizeMetadata(%q) = %q, want %q", tt.in, got, tt.want)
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
