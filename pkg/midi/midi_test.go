package midi

import (
	"encoding/binary"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func createMidiFile(t *testing.T, path string, tracks [][]byte) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create midi file: %v", err)
	}
	defer f.Close()

	// Header.
	f.WriteString("MThd")
	binary.Write(f, binary.BigEndian, uint32(6))
	binary.Write(f, binary.BigEndian, uint16(1)) // Type 1.
	binary.Write(f, binary.BigEndian, uint16(len(tracks)))
	binary.Write(f, binary.BigEndian, uint16(480)) // Division.

	for _, track := range tracks {
		f.WriteString("MTrk")
		binary.Write(f, binary.BigEndian, uint32(len(track)))
		f.Write(track)
	}
}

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

func TestSequences(t *testing.T) {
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

	tests := []struct {
		want   map[string][]string
		name   string
		tracks [][]byte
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			midiPath := filepath.Join(t.TempDir(), "notes.mid")
			createMidiFile(t, midiPath, tt.tracks)

			sequences, err := Sequences(midiPath)
			if err != nil {
				t.Fatal(err)
			}

			got := make(map[string][]string, len(sequences))
			for instrument, difficulties := range sequences {
				got[instrument] = slices.Sorted(maps.Keys(difficulties))
			}

			if !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("Sequences difficulties = %v, want %v", got, tt.want)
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
		endOfTrack := []byte{0x00, 0xFF, 0x2F, 0x00}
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

		tests := []struct {
			name  string
			track []byte
			// wantSame lists the difficulties whose sequences must be equal.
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
				midiPath := filepath.Join(t.TempDir(), "notes.mid")
				createMidiFile(t, midiPath, [][]byte{tt.track})

				sequences, err := Sequences(midiPath)
				if err != nil {
					t.Fatalf("Sequences failed: %v", err)
				}

				single := sequences["Single"]
				if len(single) != len(tt.wantSame) {
					t.Fatalf("Sequences = %q, want difficulties %v", single, tt.wantSame)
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

func TestChunkErr(t *testing.T) {
	tests := []struct {
		err     error
		name    string
		wantErr bool
	}{
		{name: "end of file", err: io.EOF},
		{name: "unexpected end of file", err: io.ErrUnexpectedEOF},
		{name: "read failure", err: syscall.EIO, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := chunkErr("read", tt.err)
			if (err != nil) != tt.wantErr {
				t.Fatalf("chunkErr() = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr && !errors.Is(err, tt.err) {
				t.Errorf("chunkErr() = %v, want it to wrap %v", err, tt.err)
			}
		})
	}
}
