package notes

import (
	"bytes"
	"encoding/binary"
	"errors"
	"maps"
	"slices"
	"testing"
)

// endOfTrack ends a track with no delta.
var endOfTrack = []byte{0x00, 0xFF, 0x2F, 0x00}

// tempoTrack sets 150 BPM (400000 µs per beat).
var tempoTrack = slices.Concat(trackNameEvent("song"), []byte{0x00, 0xFF, 0x51, 0x03, 0x06, 0x1A, 0x80}, endOfTrack)

// runningGuitar is written as charting tools do, with running status and 0x81 note-offs on channel 1:
// Expert and Hard green at 0, Expert ending at 48 and Hard at 96 on running status, then an Expert open
// note (a Phase Shift phrase around green) at 192.
var runningGuitar = slices.Concat(trackNameEvent("PART GUITAR"), []byte{
	0x00, 0x91, 96, 100,
	0x00, 84, 100,
	0x30, 0x81, 96, 64,
	0x30, 84, 64,
	0x60, 0xF0, 0x08, 'P', 'S', 0, 0, 3, 1, 1, 0xF7,
	0x00, 0x91, 96, 100,
	0x30, 0x81, 96, 64,
	0x00, 0xF0, 0x08, 'P', 'S', 0, 0, 3, 1, 0, 0xF7,
}, endOfTrack)

// explicitGuitar spells out every status and ends notes with velocity 0 note-ons: Expert green and red at
// 0, both ending at 48.
var explicitGuitar = slices.Concat(trackNameEvent("PART GUITAR"), []byte{
	0x00, 0x90, 96, 100,
	0x00, 0x90, 97, 100,
	0x30, 0x90, 96, 0,
	0x00, 0x90, 97, 0,
}, endOfTrack)

// midiData returns a format 1 file at 192 ticks per beat holding tracks.
func midiData(tracks ...[]byte) []byte {
	data := []byte("MThd")
	data = binary.BigEndian.AppendUint32(data, 6)
	data = binary.BigEndian.AppendUint16(data, 1)
	data = binary.BigEndian.AppendUint16(data, uint16(len(tracks)))
	data = binary.BigEndian.AppendUint16(data, 192)

	for _, track := range tracks {
		data = append(data, "MTrk"...)
		data = binary.BigEndian.AppendUint32(data, uint32(len(track)))
		data = append(data, track...)
	}

	return data
}

// trackNameEvent returns a track name meta event for name with no delta.
func trackNameEvent(name string) []byte {
	return append([]byte{0x00, 0xFF, 0x03, byte(len(name))}, name...)
}

func TestInstrumentForTrack(t *testing.T) {
	tests := []struct {
		name  string
		track string
		want  string
	}{
		{name: "guitar", track: "PART GUITAR", want: "Single"},
		{name: "gems", track: "T1 GEMS", want: "Single"},
		{name: "lowercase", track: "part guitar", want: "Single"},
		{name: "coop", track: "PART GUITAR COOP", want: "DoubleGuitar"},
		{name: "ghl coop", track: "PART GUITAR COOP GHL", want: "GHLCoop"},
		{name: "ghl guitar", track: "PART GUITAR GHL", want: "GHLGuitar"},
		{name: "drums 2x", track: "PART DRUMS_2X", want: "Drums"},
		{name: "keys", track: "PART KEYS", want: "Keyboard"},
		{name: "keys animation", track: "PART KEYS_ANIM_LH", want: ""},
		{name: "events", track: "EVENTS", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := instrumentForTrack(tt.track); got != tt.want {
				t.Errorf("instrumentForTrack(%q) = %q, want %q", tt.track, got, tt.want)
			}
		})
	}
}

func TestMIDISequences(t *testing.T) {
	guitar := append(trackNameEvent("PART GUITAR"),
		0x00, 0x90, 96, 100, // Expert.
		0x10, 0x90, 84, 100, // Hard.
		0x10, 0x80, 84, 0, // Note off.
		0x00, 0xF0, 0x02, 0x01, 0xF7, // Sysex.
		0x00, 0xFF, 0x2F, 0x00,
	)
	// Running status: one 0x90 status byte, then data-only events.
	bass := append(trackNameEvent("PART BASS"), 0x00, 0x90, 60, 100, 0x10, 61, 100, 0x00, 0xFF, 0x2F, 0x00)
	events := append(trackNameEvent("EVENTS"), 0x00, 0xFF, 0x01, 0x05, 'h', 'e', 'l', 'l', 'o', 0x00, 0xFF, 0x2F, 0x00)

	// Notes before the name event still count.
	late := append([]byte{0x00, 0x90, 96, 100}, trackNameEvent("PART DRUMS")...)
	// A track the walker gives up on (system message) must not misalign the next track.
	broken := append(trackNameEvent("PART KEYS"), 0x00, 0xF2, 0x01, 0x02, 0x00, 0x90, 96, 100, 0xDE, 0xAD)
	hardBass := append(trackNameEvent("PART BASS"), 0x00, 0x90, 84, 100)
	// GHL open (58) and W1 (59) sit below the 5-fret Easy range.
	ghlEasy := append(trackNameEvent("PART GUITAR GHL"), 0x00, 0x90, 58, 100, 0x10, 0x90, 59, 100)

	// cut drops that many bytes from the end of the file: a file that ends early still yields what it holds.
	tests := []struct {
		cut    int
		name   string
		tracks [][]byte
		want   map[string][]string
	}{
		{
			name:   "multiple tracks",
			tracks: [][]byte{events, guitar, bass},
			want:   map[string][]string{"Single": {"Expert", "Hard"}, "Bass": {"Easy"}},
		},
		{
			name:   "track ordering and alignment",
			tracks: [][]byte{late, broken, hardBass},
			want:   map[string][]string{"Drums": {"Expert"}, "Bass": {"Hard"}},
		},
		{
			name:   "GHL open and W1 lanes",
			tracks: [][]byte{ghlEasy},
			want:   map[string][]string{"GHLGuitar": {"Easy"}},
		},
		{
			name:   "file ending inside a track",
			cut:    len(endOfTrack) + 3,
			tracks: [][]byte{guitar, bass},
			want:   map[string][]string{"Single": {"Expert", "Hard"}, "Bass": {"Easy"}},
		},
		{
			name:   "file ending inside a track header",
			cut:    len(bass) + 3,
			tracks: [][]byte{guitar, bass},
			want:   map[string][]string{"Single": {"Expert", "Hard"}},
		},
		{
			name:   "file ending before a listed track",
			cut:    len(bass) + 8,
			tracks: [][]byte{guitar, bass},
			want:   map[string][]string{"Single": {"Expert", "Hard"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := midiData(tt.tracks...)

			sequences, err := midiSequences(data[:len(data)-tt.cut])
			if err != nil {
				t.Fatal(err)
			}

			got := make(map[string][]string, len(sequences))
			for instrument, difficulties := range sequences {
				got[instrument] = slices.Sorted(maps.Keys(difficulties))
			}

			if !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("midiSequences difficulties = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("identical notes", func(t *testing.T) {
		// Track with Expert and Hard having identical notes.
		// Expert: 96, 97
		// Hard: 84, 85
		// Event: Delta=0, NoteOn(96), Vel=100; Delta=0, NoteOn(97), Vel=100.
		// Notes normalize to difficulty-relative values, so these three difficulties
		// are all identical (relative notes 0, 1).
		expertNotes := []byte{0x00, 0x90, 96, 100, 0x00, 0x90, 97, 100}
		hardNotes := []byte{0x00, 0x90, 84, 100, 0x00, 0x90, 85, 100}
		mediumNotes := []byte{0x00, 0x90, 72, 100, 0x00, 0x90, 73, 100}
		trackName := []byte{0x00, 0xFF, 0x03, 0x0B, 'P', 'A', 'R', 'T', ' ', 'G', 'U', 'I', 'T', 'A', 'R'}

		interleaved := trackNameEvent("PART GUITAR")
		for range 3 {
			interleaved = append(interleaved,
				0x83, 0x60, 0x90, 96, 100, // Delta 480: Expert green.
				0x00, 0x90, 84, 100, // Hard green.
				0x00, 0x90, 72, 100, // Medium green.
			)
		}

		interleaved = append(interleaved, endOfTrack...)

		// Each case's wantSame lists the difficulties whose sequences must be equal.
		tests := []struct {
			name     string
			track    []byte
			wantSame []string
		}{
			{name: "two identical difficulties", track: slices.Concat(trackName, expertNotes, hardNotes, endOfTrack), wantSame: []string{"Expert", "Hard"}},
			{name: "three identical difficulties", track: slices.Concat(trackName, expertNotes, hardNotes, mediumNotes, endOfTrack), wantSame: []string{"Expert", "Hard", "Medium"}},
			// Real charts write each tick's notes for all difficulties back to back (delta 480, 0, 0), so the
			// per-difficulty deltas differ even when the notes are identical.
			{name: "interleaved identical difficulties", track: interleaved, wantSame: []string{"Expert", "Hard", "Medium"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				sequences, err := midiSequences(midiData(tt.track))
				if err != nil {
					t.Fatalf("midiSequences failed: %v", err)
				}

				single := sequences["Single"]
				if len(single) != len(tt.wantSame) {
					t.Fatalf("midiSequences = %q, want difficulties %v", single, tt.wantSame)
				}

				for _, difficulty := range tt.wantSame {
					if single[difficulty] == "" || single[difficulty] != single[tt.wantSame[0]] {
						t.Fatalf("%s differs from %s: %q", difficulty, tt.wantSame[0], single)
					}
				}
			})
		}
	})
}

func TestParseMIDI(t *testing.T) {
	smpte := midiData(tempoTrack)
	smpte[12] = 0xE7

	tests := []struct {
		data    []byte
		name    string
		wantErr bool
	}{
		{name: "valid", data: midiData(tempoTrack, runningGuitar)},
		{name: "bytes after the header's tracks", data: append(midiData(tempoTrack, runningGuitar), 0, 0)},
		{name: "not midi", data: []byte("RIFF0000000000"), wantErr: true},
		{name: "smpte", data: smpte, wantErr: true},
		{name: "truncated track", data: midiData(tempoTrack)[:30], wantErr: true},
		{name: "data byte first", data: midiData(slices.Concat(trackNameEvent("PART GUITAR"), []byte{0x00, 96, 100}, endOfTrack)), wantErr: true},
		{name: "system message", data: midiData(slices.Concat([]byte{0x00, 0xF2, 0, 0}, endOfTrack)), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := parseMIDI(tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseMIDI error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if file.resolution != 192 || !slices.Equal(file.tempos, []midiTempo{{microsPerBeat: 400000}}) {
				t.Errorf("parseMIDI = resolution %d, tempos %v, want 192 and 400000 µs at 0", file.resolution, file.tempos)
			}
		})
	}
}

func TestMIDIFileAddGems(t *testing.T) {
	tests := []struct {
		gems  map[string][]gem
		name  string
		track []byte
	}{
		{
			// The run before Hard's running-status note-off at 96 ends on a note-on, so that note-off
			// spells out its status until the gems are removed.
			name:  "running status broken by a note-on",
			track: runningGuitar,
			gems:  map[string][]gem{"Medium": {{fret: 1, length: 6, tick: 0}, {fret: 3, length: 48, tick: 60}}},
		},
		{
			name:  "open note",
			track: runningGuitar,
			gems:  map[string][]gem{"Medium": {{length: 48, open: true, tick: 192}}, "Easy": {{fret: 2, length: 6, tick: 0}}},
		},
		{
			name:  "explicit statuses",
			track: explicitGuitar,
			gems:  map[string][]gem{"Medium": {{fret: 0, length: 6, tick: 0}, {fret: 1, length: 6, tick: 0}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := midiData(tempoTrack, tt.track)

			file, err := parseMIDI(original)
			if err != nil {
				t.Fatal(err)
			}

			before := file.gems("Single")

			if err = file.addGems("Single", tt.gems); err != nil {
				t.Fatal(err)
			}

			after := file.gems("Single")

			for difficulty, want := range tt.gems {
				if got := after[difficulty]; !slices.Equal(got, want) {
					t.Errorf("%s gems = %+v, want %+v", difficulty, got, want)
				}
			}

			for difficulty, gems := range before {
				if !slices.Equal(after[difficulty], gems) {
					t.Errorf("%s gems = %+v, want them untouched: %+v", difficulty, after[difficulty], gems)
				}
			}

			if err = file.removeGems("Single", slices.Collect(maps.Keys(tt.gems))); err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(file.data, original) {
				t.Errorf("after removing = % x\nwant the original % x", file.data, original)
			}
		})
	}

	t.Run("ends with the track", func(t *testing.T) {
		file, err := parseMIDI(midiData(tempoTrack, explicitGuitar))
		if err != nil {
			t.Fatal(err)
		}

		if err = file.addGems("Single", map[string][]gem{"Easy": {{length: 100, tick: 40}}}); err != nil {
			t.Fatal(err)
		}

		if got := file.gems("Single")["Easy"]; !slices.Equal(got, []gem{{length: 8, tick: 40}}) {
			t.Errorf("Easy gems = %+v, want the note cut at the end of the track (48)", got)
		}
	})

	t.Run("no track", func(t *testing.T) {
		file, err := parseMIDI(midiData(tempoTrack))
		if err != nil {
			t.Fatal(err)
		}

		if err = file.addGems("Single", map[string][]gem{"Easy": {{tick: 0}}}); err == nil {
			t.Error("addGems without a guitar track succeeded")
		}
	})
}

func TestMIDIFileGems(t *testing.T) {
	file, err := parseMIDI(midiData(tempoTrack, runningGuitar))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]gem{
		"Expert": {{length: 48, tick: 0}, {length: 48, open: true, tick: 192}},
		"Hard":   {{length: 96, tick: 0}},
	}

	if got := file.gems("Single"); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("gems = %+v, want %+v", got, want)
	}

	if got := file.gems("Bass"); got != nil {
		t.Errorf("gems without a bass track = %+v, want nil", got)
	}

	explicit, err := parseMIDI(midiData(tempoTrack, explicitGuitar))
	if err != nil {
		t.Fatal(err)
	}

	if got := explicit.gems("Single")["Expert"]; !slices.Equal(got, []gem{{length: 48, tick: 0}, {fret: 1, length: 48, tick: 0}}) {
		t.Errorf("Expert gems = %+v, want velocity 0 note-ons to end notes", got)
	}

	// Tracks whose gems would be misread give none, so nothing is generated into them.
	unreadable := []struct {
		name   string
		tracks [][]byte
	}{
		{name: "two guitar tracks", tracks: [][]byte{runningGuitar, explicitGuitar}},
		{name: "enhanced opens", tracks: [][]byte{slices.Concat(trackNameEvent("PART GUITAR"), []byte{0x00, 0xFF, 0x01, 16}, []byte("[ENHANCED_OPENS]"), explicitGuitar[15:])}},
		{name: "open phrase for every difficulty", tracks: [][]byte{slices.Concat(trackNameEvent("PART GUITAR"), []byte{0x00, 0xF0, 0x08, 'P', 'S', 0, 0, 0xFF, 1, 1, 0xF7}, explicitGuitar[15:])}},
	}

	for _, tt := range unreadable {
		t.Run(tt.name, func(t *testing.T) {
			file, err := parseMIDI(midiData(append([][]byte{tempoTrack}, tt.tracks...)...))
			if err != nil {
				t.Fatal(err)
			}

			if got := file.gems("Single"); got != nil {
				t.Errorf("gems = %+v, want nil", got)
			}
		})
	}
}

func TestMIDIFileRemoveGems(t *testing.T) {
	original := midiData(tempoTrack, runningGuitar)

	tests := []struct {
		difficulties []string
		name         string
		want         map[string][]gem
		wantErr      error
	}{
		{name: "absent difficulty", difficulties: []string{"Easy"}, want: map[string][]gem{
			"Expert": {{length: 48, tick: 0}, {length: 48, open: true, tick: 192}},
			"Hard":   {{length: 96, tick: 0}},
		}},
		{name: "with its open phrases", difficulties: []string{"Expert"}, want: map[string][]gem{"Hard": {{length: 96, tick: 0}}}},
		{name: "unknown difficulty", difficulties: []string{"Insane"}, wantErr: errors.New("unknown difficulty")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := parseMIDI(original)
			if err != nil {
				t.Fatal(err)
			}

			if err = file.removeGems("Single", tt.difficulties); (err != nil) != (tt.wantErr != nil) {
				t.Fatalf("removeGems error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantErr != nil {
				return
			}

			if got := file.gems("Single"); !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Errorf("gems = %+v, want %+v", got, tt.want)
			}

			if _, ok := file.track("Single").openPhrases()["Expert"]; ok && slices.Contains(tt.difficulties, "Expert") {
				t.Error("Expert's open phrases remain")
			}
		})
	}
}

func TestAppendVLQ(t *testing.T) {
	tests := []struct {
		name  string
		value uint32
		want  []byte
	}{
		{name: "zero", value: 0, want: []byte{0x00}},
		{name: "largest one byte", value: 0x7F, want: []byte{0x7F}},
		{name: "smallest two bytes", value: 0x80, want: []byte{0x81, 0x00}},
		{name: "largest two bytes", value: 0x3FFF, want: []byte{0xFF, 0x7F}},
		{name: "smallest three bytes", value: 0x4000, want: []byte{0x81, 0x80, 0x00}},
		{name: "largest four bytes", value: 0x0FFFFFFF, want: []byte{0xFF, 0xFF, 0xFF, 0x7F}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := appendVLQ(nil, tt.value)
			if !bytes.Equal(got, tt.want) {
				t.Errorf("appendVLQ(%#x) = % x, want % x", tt.value, got, tt.want)
			}

			if value, end, err := readVLQ(got, 0); err != nil || value != tt.value || end != len(got) {
				t.Errorf("readVLQ(% x) = %#x, %d, %v, want %#x", got, value, end, err, tt.value)
			}
		})
	}
}
