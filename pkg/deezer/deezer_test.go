package deezer

import (
	"slices"
	"testing"
)

func TestDecode(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    []Track
		wantErr bool
	}{
		{
			name: "tracks with a preview",
			body: `{"data":[{"title":"Synergy","preview":"https://cdn/a.mp3","artist":{"name":"Dance Gavin Dance"},"album":{"title":"Jackpot Juicer"}},{"title":"No Preview","preview":"","artist":{"name":"X"},"album":{"title":"Y"}}]}`,
			want: []Track{{Album: "Jackpot Juicer", Artist: "Dance Gavin Dance", PreviewURL: "https://cdn/a.mp3", Title: "Synergy"}},
		},
		{name: "quota error", body: `{"error":{"type":"Exception","message":"Quota limit exceeded","code":4}}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tracks, err := decode([]byte(tt.body))
			if (err != nil) != tt.wantErr || !slices.Equal(tracks, tt.want) {
				t.Fatalf("decode = %v, %v; want %v, error %v", tracks, err, tt.want, tt.wantErr)
			}
		})
	}
}
