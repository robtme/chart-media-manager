// Package midi reads which instruments and difficulties a notes.mid charts, straight from its Standard
// MIDI File tracks.
package midi

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	midiHeaderID   = "MThd"
	midiTrackID    = "MTrk"
	midiHeaderSize = 14
	// midiHeaderBodySize is the header chunk length the format defines; a longer one carries extra bytes.
	midiHeaderBodySize = 6
	midiTrackHdrSize   = 8

	// Buffer sizes.
	maxTrackNameSize = 256
	readBufferSize   = 16384

	// MIDI status bytes.
	statusMask       = 0xF0
	statusMetaEvent  = 0xFF
	statusSysExEnd   = 0xF7
	statusSysExStart = 0xF0
	statusSystem     = 0xF0

	// MIDI message types.
	msgChannelPressure = 0xD0
	msgNoteOff         = 0x80
	msgNoteOn          = 0x90
	msgProgramChange   = 0xC0

	// Meta event types.
	metaTrackName = 0x03

	// vlqMaxBytes is the longest variable-length quantity the format allows.
	vlqMaxBytes = 4
)

// errNotMIDI is returned for a file that doesn't start with a MIDI header.
var errNotMIDI = errors.New("not a midi file")

// difficultyRanges are the note numbers each difficulty's 5-fret gems use, from the lowest note (green).
var difficultyRanges = []struct {
	name     string
	min, max byte
}{
	{"Expert", 96, 100},
	{"Hard", 84, 88},
	{"Medium", 72, 76},
	{"Easy", 60, 64},
}

// mapping pairs a track-name fragment with its instrument.
type mapping struct {
	key   string
	value string
}

// trackMapping is matched by substring in this order, so a more specific name wins over a shorter one
// the same track name contains ("PART GUITAR COOP" is co-op, not "PART GUITAR").
var trackMapping = []mapping{
	{"GUITAR COOP GHL", "GHLCoop"},
	{"GUITAR COOP", "DoubleGuitar"},
	{"PART GUITAR GHL", "GHLGuitar"},
	{"PART GUITAR", "Single"},
	{"T1 GEMS", "Single"},
	{"PART BASS GHL", "GHLBass"},
	{"PART BASS", "Bass"},
	{"PART DRUMS", "Drums"},
	{"PART KEYS", "Keyboard"},
	{"PART RHYTHM GHL", "GHLRhythm"},
	{"PART RHYTHM", "Rhythm"},
}

// instrumentForTrack maps a MIDI track name to its instrument.
func instrumentForTrack(trackName string) (string, bool) {
	upper := strings.ToUpper(trackName)

	// Animation tracks (PART KEYS_ANIM_LH) reuse note numbers in the difficulty ranges but aren't charts.
	if strings.Contains(upper, "ANIM") {
		return "", false
	}

	for _, m := range trackMapping {
		if strings.Contains(upper, m.key) {
			return m.value, true
		}
	}

	return "", false
}

// Sequences returns each instrument's charted difficulties mapped to their (absolute tick, relative
// note, velocity) events. Absolute ticks and relative notes make copied difficulties compare equal:
// deltas depend on how a track interleaves its difficulties, and each difficulty uses its own notes.
func Sequences(path string) (map[string]map[string]string, error) {
	events := make(map[string]map[string][]byte)

	err := walkFile(path, func(instrument string) func(tick uint32, key byte, velocity byte) {
		return func(tick uint32, key byte, velocity byte) {
			difficulty, relative, ok := difficultyForKey(key, strings.HasPrefix(instrument, "GHL"))
			if !ok {
				return
			}

			if events[instrument] == nil {
				events[instrument] = make(map[string][]byte)
			}

			data := binary.BigEndian.AppendUint32(events[instrument][difficulty], tick)
			events[instrument][difficulty] = append(data, relative, velocity)
		}
	})
	if err != nil {
		return nil, err
	}

	sequences := make(map[string]map[string]string, len(events))
	for instrument, difficulties := range events {
		sequences[instrument] = make(map[string]string, len(difficulties))
		for difficulty, data := range difficulties {
			sequences[instrument][difficulty] = string(data)
		}
	}

	return sequences, nil
}

// walkFile reads every chart track in a .mid file. For each track named after an instrument, it asks
// forTrack for a note handler and passes it the track's note-on events.
func walkFile(path string, forTrack func(instrument string) func(tick uint32, key byte, velocity byte)) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open midi: %w", err)
	}
	defer file.Close()

	br := bufio.NewReaderSize(file, readBufferSize)

	var header [midiHeaderSize]byte
	if _, err = io.ReadFull(br, header[:]); err != nil {
		return fmt.Errorf("read midi header: %w", err)
	}

	if string(header[:4]) != midiHeaderID {
		return errNotMIDI
	}

	if length := binary.BigEndian.Uint32(header[4:8]); length > midiHeaderBodySize {
		if _, err = io.CopyN(io.Discard, br, int64(length-midiHeaderBodySize)); err != nil {
			return chunkErr("skip midi header", err)
		}
	}

	for tracks := binary.BigEndian.Uint16(header[10:12]); tracks > 0; {
		var trackHeader [midiTrackHdrSize]byte
		if _, err = io.ReadFull(br, trackHeader[:]); err != nil {
			return chunkErr("read midi track header", err)
		}

		// Chunks of other types are skipped by their length and don't count as tracks.
		if string(trackHeader[:4]) != midiTrackID {
			if _, err = io.CopyN(io.Discard, br, int64(binary.BigEndian.Uint32(trackHeader[4:8]))); err != nil {
				return chunkErr("skip midi chunk", err)
			}

			continue
		}

		tracks--

		// Every track is read through a reader limited to its declared length and always drained, so
		// stopping early inside one never misaligns the next track header.
		track := bufio.NewReader(io.LimitReader(br, int64(binary.BigEndian.Uint32(trackHeader[4:8]))))

		// The name event usually comes first but isn't guaranteed to, so notes are held until the
		// whole track has been read.
		var name string
		var trackNotes []noteEvent

		walkTrack(track, func(n string) { name = n }, func(tick uint32, key byte, velocity byte) {
			trackNotes = append(trackNotes, noteEvent{tick: tick, key: key, velocity: velocity})
		})

		if _, err = io.Copy(io.Discard, track); err != nil {
			return fmt.Errorf("skip midi track: %w", err)
		}

		if instrument, ok := instrumentForTrack(name); ok {
			onNote := forTrack(instrument)
			for _, note := range trackNotes {
				onNote(note.tick, note.key, note.velocity)
			}
		}
	}

	return nil
}

// chunkErr reports a read failure between chunks. A file that merely ends early still yields whatever
// tracks came before, so only EOF is not an error.
func chunkErr(action string, err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}

	return fmt.Errorf("%s: %w", action, err)
}

type noteEvent struct {
	tick          uint32
	key, velocity byte
}

// walkTrack decodes one track's events, reporting its name and every note-on. It stops at the end of
// the track or at anything it can't decode.
func walkTrack(br *bufio.Reader, onName func(string), onNote func(tick uint32, key byte, velocity byte)) { //nolint:gocognit // One event loop over the SMF track format.
	var runningStatus byte
	var tick uint32

	named := false

	for {
		delta, err := readVLQ(br)
		if err != nil {
			return
		}

		tick += delta

		status, err := br.ReadByte()
		if err != nil {
			return
		}

		switch {
		case status == statusMetaEvent:
			runningStatus = 0

			metaType, err := br.ReadByte()
			if err != nil {
				return
			}

			length, err := readVLQ(br)
			if err != nil {
				return
			}

			if metaType == metaTrackName && !named && length <= maxTrackNameSize {
				name := make([]byte, length)
				if _, err = io.ReadFull(br, name); err != nil {
					return
				}

				named = true
				onName(string(name))

				continue
			}

			if _, err = br.Discard(int(length)); err != nil {
				return
			}
		case status == statusSysExStart || status == statusSysExEnd:
			runningStatus = 0

			length, err := readVLQ(br)
			if err != nil {
				return
			}

			if _, err = br.Discard(int(length)); err != nil {
				return
			}
		case status&statusMask == statusSystem:
			// System common/realtime messages never appear in chart files; their lengths vary, so
			// rather than guess the rest of the track is skipped.
			return
		default:
			data1 := status
			if status < msgNoteOff {
				// Running status: this byte is already the first data byte.
				if runningStatus == 0 {
					return
				}

				status = runningStatus
			} else {
				runningStatus = status

				if data1, err = br.ReadByte(); err != nil {
					return
				}
			}

			msgType := status & statusMask
			if msgType == msgProgramChange || msgType == msgChannelPressure {
				continue
			}

			data2, err := br.ReadByte()
			if err != nil {
				return
			}

			if msgType == msgNoteOn && data2 > 0 {
				onNote(tick, data1, data2)
			}
		}
	}
}

// readVLQ reads a variable-length quantity.
func readVLQ(br *bufio.Reader) (uint32, error) {
	var value uint32

	for range vlqMaxBytes {
		b, err := br.ReadByte()
		if err != nil {
			return 0, err //nolint:wrapcheck // Only ever compared against EOF by walkTrack.
		}

		value = value<<7 | uint32(b&0x7F)

		if b < 0x80 {
			return value, nil
		}
	}

	return value, nil
}

// difficultyForKey maps a note number to its difficulty and the gem's position within it. A GHL
// difficulty starts two notes lower, with its open and W1 lanes.
func difficultyForKey(key byte, ghl bool) (string, byte, bool) {
	for _, r := range difficultyRanges {
		low := r.min
		if ghl {
			low -= 2
		}

		if key >= low && key <= r.max {
			return r.name, key - low, true
		}
	}

	return "", 0, false
}
