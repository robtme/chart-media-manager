package model

import (
	"errors"
	"slices"
	"testing"
)

func TestSongValidate(t *testing.T) {
	tests := []struct {
		name    string
		song    Song
		wantErr error
	}{
		{
			name: "valid",
			song: Song{LibraryID: "lib-1", Directory: "Artist - Song"},
		},
		{
			name:    "missing library ID",
			song:    Song{Directory: "Artist - Song"},
			wantErr: ErrSongMissingLibraryID,
		},
		{
			name:    "missing directory",
			song:    Song{LibraryID: "lib-1"},
			wantErr: ErrSongMissingDirectory,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.song.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestSongFilterMatches(t *testing.T) {
	song := &Song{
		Artist:      "Metallica",
		Name:        "One",
		Icon:        "gh3",
		Instruments: map[string][]string{"Single": {"Hard", "Expert"}, "DoubleBass": {"Expert"}, "DoubleRhythm": {"Expert"}},
	}

	tests := []struct {
		filter SongFilter
		name   string
		want   bool
	}{
		{name: "empty", want: true},
		{name: "artist substring", filter: SongFilter{Artist: "metal"}, want: true},
		{name: "artist miss", filter: SongFilter{Artist: "Slayer"}},
		{name: "search", filter: SongFilter{Search: "ONE"}, want: true},
		{name: "search miss", filter: SongFilter{Search: "Lithium"}},
		{name: "icon exact", filter: SongFilter{Icon: "GH3"}, want: true},
		{name: "icon not substring", filter: SongFilter{Icon: "gh"}},
		{name: "instrument alias", filter: SongFilter{Instrument: "guitar"}, want: true},
		{name: "bass matches DoubleBass", filter: SongFilter{Instrument: "bass"}, want: true},
		{name: "rhythm matches DoubleRhythm", filter: SongFilter{Instrument: "rhythm"}, want: true},
		{name: "instrument miss", filter: SongFilter{Instrument: "drums"}},
		{name: "difficulty", filter: SongFilter{Difficulty: "hard"}, want: true},
		{name: "difficulty miss", filter: SongFilter{Difficulty: "Easy"}},
		{name: "archived ignored", filter: SongFilter{Archived: new(true)}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.Matches(song); got != tt.want {
				t.Errorf("Matches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScanResultsMerge(t *testing.T) {
	tests := []struct {
		name  string
		base  ScanResults
		other ScanResults
		want  ScanResults
	}{
		{name: "empty", want: ScanResults{}},
		{
			name:  "appends every list",
			base:  ScanResults{ValidSongs: []*Song{{ID: "a"}}, Unavailable: []string{"x"}},
			other: ScanResults{ValidSongs: []*Song{{ID: "b"}}, InvalidSongs: []*Song{{ID: "c"}}, SongsToArchive: []*Song{{ID: "d"}}, Unavailable: []string{"y"}},
			want:  ScanResults{ValidSongs: []*Song{{ID: "a"}, {ID: "b"}}, InvalidSongs: []*Song{{ID: "c"}}, SongsToArchive: []*Song{{ID: "d"}}, Unavailable: []string{"x", "y"}},
		},
	}

	ids := func(songs []*Song) []string {
		var out []string
		for _, song := range songs {
			out = append(out, song.ID)
		}

		return out
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.base.Merge(&tt.other)

			for name, pair := range map[string][2][]string{
				"valid":       {ids(tt.base.ValidSongs), ids(tt.want.ValidSongs)},
				"invalid":     {ids(tt.base.InvalidSongs), ids(tt.want.InvalidSongs)},
				"to archive":  {ids(tt.base.SongsToArchive), ids(tt.want.SongsToArchive)},
				"unavailable": {tt.base.Unavailable, tt.want.Unavailable},
			} {
				if !slices.Equal(pair[0], pair[1]) {
					t.Errorf("%s = %v, want %v", name, pair[0], pair[1])
				}
			}
		})
	}
}

func TestHasDifficulty(t *testing.T) {
	tests := []struct {
		name         string
		difficulties []string
		difficulty   string
		want         bool
	}{
		{name: "same case", difficulties: []string{"Hard"}, difficulty: "Hard", want: true},
		{name: "other case", difficulties: []string{"Hard"}, difficulty: "hard", want: true},
		{name: "miss", difficulties: []string{"Hard"}, difficulty: "Easy"},
		{name: "empty", difficulty: "Easy"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HasDifficulty(tt.difficulties, tt.difficulty); got != tt.want {
				t.Errorf("HasDifficulty() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSameInstrument(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{a: "Single", b: "guitar", want: true},
		{a: "DRUMS", b: "drums", want: true},
		{a: "DoubleBass", b: "bass", want: true},
		{a: "Keyboard", b: "keys", want: true},
		{a: "Single", b: "bass"},
	}

	for _, tt := range tests {
		t.Run(tt.a+"/"+tt.b, func(t *testing.T) {
			if got := SameInstrument(tt.a, tt.b); got != tt.want {
				t.Errorf("SameInstrument(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestSourceInstrumentName(t *testing.T) {
	tests := map[string]string{
		"Single":      "guitar",
		"DoubleBass":  "bass",
		"Keyboard":    "keys",
		"GHLGuitar":   "guitarghl",
		"Drums":       "drums",
		"guitar":      "guitar",
		"SomethingUp": "somethingup",
	}

	for instrument, want := range tests {
		t.Run(instrument, func(t *testing.T) {
			if got := SourceInstrumentName(instrument); got != want {
				t.Errorf("SourceInstrumentName(%q) = %q, want %q", instrument, got, want)
			}
		})
	}
}

func TestHideSongPaths(t *testing.T) {
	songs := []*Song{{Directory: "a"}, {Directory: "b/c"}}

	HideSongPaths(songs...)

	for _, song := range songs {
		if song.Directory != "" {
			t.Errorf("Directory = %q, want empty", song.Directory)
		}
	}
}
