package notes

import (
	"bytes"
	"slices"
	"testing"
)

// namedTrack returns a track named name holding events, ended.
func namedTrack(name string, events ...byte) []byte {
	return slices.Concat(trackNameEvent(name), events, endOfTrack)
}

// midiAt120 returns midiData with a 120 BPM tempo track ahead of tracks.
func midiAt120(tracks ...[]byte) []byte {
	return midiData(append([][]byte{namedTrack("song", 0x00, 0xFF, 0x51, 0x03, 0x07, 0xA1, 0x20)}, tracks...)...)
}

// expertGuitar is Expert-only guitar on running status: green, red and an open note (a Phase Shift
// phrase around green) a beat apart, then a two-beat orange sustain.
var expertGuitar = namedTrack("PART GUITAR",
	0x00, 0x91, 96, 100,
	0x18, 0x81, 96, 64,
	0x81, 0x28, 0x91, 97, 100,
	0x18, 0x81, 97, 64,
	0x81, 0x28, 0xF0, 0x08, 'P', 'S', 0, 0, 3, 1, 1, 0xF7,
	0x00, 0x91, 96, 100,
	0x18, 0x81, 96, 64,
	0x00, 0xF0, 0x08, 'P', 'S', 0, 0, 3, 1, 0, 0xF7,
	0x81, 0x28, 0x91, 100, 100,
	0x83, 0x00, 0x81, 100, 64,
)

func TestReduceMIDI(t *testing.T) {
	// Drums aren't reduced, and a part with every difficulty has nothing to add.
	drums := namedTrack("PART DRUMS", 0x00, 0x90, 96, 100, 0x10, 0x80, 96, 0)
	charted := namedTrack("PART BASS",
		0x00, 0x90, 96, 100, 0x00, 84, 100, 0x00, 72, 100, 0x00, 60, 100,
		0x10, 0x80, 96, 0, 0x00, 84, 0, 0x00, 72, 0, 0x00, 60, 0,
	)

	original := midiAt120(expertGuitar, drums, charted)

	out, added, err := reduceMIDI(original)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"HardSingle", "MediumSingle", "EasySingle"}; !slices.Equal(added, want) {
		t.Fatalf("added = %v, want %v", added, want)
	}

	file, err := parseMIDI(out)
	if err != nil {
		t.Fatal(err)
	}

	// Hard keeps every note a beat apart, open included, and the sustain; Easy plays the open note as
	// green and drops the red, as it allows only two notes in a row under 0.6s apart.
	tests := []struct {
		difficulty string
		want       []gem
	}{
		{difficulty: "Hard", want: []gem{
			{length: 6, tick: 0}, {fret: 1, length: 6, tick: 192}, {length: 6, open: true, tick: 384}, {fret: 4, length: 384, tick: 576},
		}},
		{difficulty: "Easy", want: []gem{{length: 6, tick: 0}, {length: 6, tick: 384}, {fret: 2, length: 384, tick: 576}}},
	}

	gems := file.gems("Single")

	for _, tt := range tests {
		t.Run(tt.difficulty, func(t *testing.T) {
			if got := gems[tt.difficulty]; !slices.Equal(got, tt.want) {
				t.Errorf("%s gems = %+v, want %+v", tt.difficulty, got, tt.want)
			}
		})
	}

	back, err := removeMIDISections(out, added)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(back, original) {
		t.Error("removing the generated sections must restore the file byte for byte")
	}

	// This bass mostly uses running status but spells out a redundant one, and Expert's red ends on running
	// status just after the tick generated notes start on, so removing them can't give back its bytes: bass
	// is skipped and guitar still generates.
	t.Run("inexact bass", func(t *testing.T) {
		mixedBass := namedTrack("PART BASS",
			0x00, 0x90, 96, 100,
			0x00, 0x90, 84, 100,
			0x30, 0x80, 96, 0,
			0x81, 0x10, 0x90, 97, 100,
			0x00, 0x80, 84, 0,
			0x03, 97, 0,
		)

		mixed := midiAt120(expertGuitar, mixedBass)

		out, added, err := reduceMIDI(mixed)
		if want := []string{"HardSingle", "MediumSingle", "EasySingle"}; err != nil || !slices.Equal(added, want) {
			t.Fatalf("reduceMIDI with an inexact bass = %v, %v, want %v", added, err, want)
		}

		if back, err := removeMIDISections(out, added); err != nil || !bytes.Equal(back, mixed) {
			t.Errorf("removing the generated guitar sections must restore the file byte for byte (%v)", err)
		}
	})

	t.Run("fully charted", func(t *testing.T) {
		if same, none, err := reduceMIDI(midiAt120(charted)); err != nil || none != nil || !bytes.Equal(same, midiAt120(charted)) {
			t.Errorf("reduceMIDI of a fully charted file = %v, %v, want it unchanged", none, err)
		}
	})
}

func TestRemoveMIDISections(t *testing.T) {
	generated, added, err := reduceMIDI(midiAt120(expertGuitar))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		names []string
		want  []string
	}{
		{name: "none", want: []string{"Easy", "Expert", "Hard", "Medium"}},
		{name: "unknown sections are ignored", names: []string{"Events", "ExpertGuitarNope"}, want: []string{"Easy", "Expert", "Hard", "Medium"}},
		{name: "some", names: []string{"EasySingle"}, want: []string{"Expert", "Hard", "Medium"}},
		{name: "all generated", names: added, want: []string{"Expert"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := removeMIDISections(generated, tt.names)
			if err != nil {
				t.Fatal(err)
			}

			file, err := parseMIDI(out)
			if err != nil {
				t.Fatal(err)
			}

			var got []string
			for difficulty := range file.gems("Single") {
				got = append(got, difficulty)
			}

			if slices.Sort(got); !slices.Equal(got, tt.want) {
				t.Errorf("difficulties = %v, want %v", got, tt.want)
			}
		})
	}
}
