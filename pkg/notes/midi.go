package notes

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
)

const (
	midiHeaderID   = "MThd"
	midiTrackID    = "MTrk"
	midiHeaderSize = 14
	// midiHeaderBodySize is the header chunk length the format defines; a longer one carries extra bytes.
	midiHeaderBodySize = 6
	midiTrackHdrSize   = 8

	// MIDI status bytes.
	statusMask       = 0xF0
	statusMetaEvent  = 0xFF
	statusSysExEnd   = 0xF7
	statusSysExStart = 0xF0
	statusSystem     = 0xF0

	// MIDI message types.
	msgChannelMask     = 0x0F
	msgChannelPressure = 0xD0
	msgNoteOff         = 0x80
	msgNoteOn          = 0x90
	msgProgramChange   = 0xC0

	// Meta event types.
	metaEndOfTrack = 0x2F
	metaTempo      = 0x51
	metaText       = 0x01
	metaTrackName  = 0x03

	gemVelocity = 100
	// smpteDivision marks a header division counted in SMPTE frames rather than ticks per beat.
	smpteDivision = 0x8000
	sysexOpen     = 0x01
	// vlqMaxBytes is the longest variable-length quantity the format allows.
	vlqMaxBytes = 4
)

// Added events sort by tick, then by this rank, so a lane's note ends before the next one on its tick
// starts, and an open phrase ends before the next opens.
const (
	rankNoteOff = iota
	rankSysexOff
	rankSysexOn
	rankNoteOn
)

var (
	errNoRunningStatus = errors.New("data byte without a running status")
	errNotMIDI         = errors.New("not a midi file")
	errSMPTE           = errors.New("smpte timing is unsupported")
	errSystemMessage   = errors.New("system message in track")
	errTruncated       = errors.New("truncated midi")
	errVLQTooLong      = errors.New("variable-length quantity too long")
	errZeroResolution  = errors.New("zero midi resolution")
)

// difficultyRanges are the note numbers each difficulty's 5-fret gems use, from the lowest note (green).
var difficultyRanges = []struct {
	name     string
	min, max byte
}{
	{difficultyExpert, 96, 100},
	{difficultyHard, 84, 88},
	{difficultyMedium, 72, 76},
	{difficultyEasy, 60, 64},
}

// psSysex starts a Phase Shift sysex payload, which goes on with a difficulty (its index in
// Difficulties, or 0xFF for all), a type (sysexOpen), 1 for on or 0 for off, then statusSysExEnd.
var psSysex = []byte{'P', 'S', 0, 0}

// trackMapping is matched by substring in this order, so a more specific name wins over a shorter one
// the same track name contains ("PART GUITAR COOP" is co-op, not "PART GUITAR").
var trackMapping = []mapping{
	{"GUITAR COOP GHL", "GHLCoop"},
	{"GUITAR COOP", "DoubleGuitar"},
	{"PART GUITAR GHL", "GHLGuitar"},
	{"PART GUITAR", instrumentSingle},
	{"T1 GEMS", instrumentSingle},
	{"PART BASS GHL", "GHLBass"},
	{"PART BASS", "Bass"},
	{"PART DRUMS", instrumentDrums},
	{"PART KEYS", "Keyboard"},
	{"PART RHYTHM GHL", "GHLRhythm"},
	{"PART RHYTHM", "Rhythm"},
}

// gem is one note of a 5-fret difficulty: a lane from 0 (green) to 4 (orange), or an open note.
type gem struct {
	fret   int
	length int
	open   bool
	tick   int
}

// mapping pairs a track-name fragment with its instrument.
type mapping struct {
	key   string
	value string
}

// midiEvent is a decoded track event, located by offsets into its track's body. body is where it starts
// after its delta: its status byte, or its first data byte when it uses running status (implicit). payload
// is a meta event's data or a sysex event's bytes after its length. status is a channel event's status,
// running status included, or statusMetaEvent, statusSysExStart or statusSysExEnd.
type midiEvent struct {
	body     int
	data1    byte
	data2    byte
	end      int
	implicit bool
	meta     byte
	payload  []byte
	start    int
	status   byte
	tick     uint32
}

// midiFile is a Standard MIDI File held as its bytes. Gems are added to and removed from an instrument's track
// with every byte an edit doesn't displace left in place, so removing what was added restores the file
// exactly. resolution is its ticks per beat, and tempos its first track's tempo changes, in tick order.
type midiFile struct {
	data       []byte
	resolution int
	tempos     []midiTempo
	tracks     []midiTrack
}

// midiItem is an event of a rewritten track: an original one by index, or an added one with its status
// (0 for an original) and bytes, a channel event's data bytes or a sysex event's bytes from its status.
type midiItem struct {
	bytes    []byte
	original int
	rank     int
	status   byte
	tick     uint32
}

// midiTempo is a tempo change.
type midiTempo struct {
	microsPerBeat int
	tick          int
}

// midiTrack is an MTrk chunk. instrument is set on every track named after one.
type midiTrack struct {
	body       []byte
	events     []midiEvent
	instrument string
	start      int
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

// midiSequences is Sequences for a notes.mid: each difficulty maps to its (absolute tick, relative note,
// velocity) events. Absolute ticks and relative notes make copied difficulties compare equal:
// deltas depend on how a track interleaves its difficulties, and each difficulty uses its own notes.
// Unlike parseMIDI it reads what it can: a file or track that ends early, or holds an event it can't
// decode, still yields the notes before.
func midiSequences(data []byte) (map[string]map[string]string, error) {
	count, offset, err := midiHeader(data)

	switch {
	case errors.Is(err, errTruncated):
		// A file that ends inside its header has no tracks to read.
		count = 0
	case err != nil:
		return nil, err
	}

	events := make(map[string]map[string][]byte)

	for t, err := range midiTracks(data, offset, count) {
		// The name is read first, so a track that isn't a chart is never decoded past it.
		if instrument, ok := instrumentForTrack(trackName(t.body)); ok {
			appendNoteSequences(events, instrument, t.body)
		}

		if err != nil {
			break
		}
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

// parseMIDI reads a Standard MIDI File. Every track must decode cleanly: an edit rewrites a track's events, and
// one it can't read can't be written back.
func parseMIDI(data []byte) (*midiFile, error) {
	count, offset, err := midiHeader(data)
	if err != nil {
		return nil, err
	}

	switch division := binary.BigEndian.Uint16(data[12:14]); {
	case division&smpteDivision != 0:
		return nil, errSMPTE
	case division == 0:
		return nil, errZeroResolution
	}

	file := &midiFile{resolution: int(binary.BigEndian.Uint16(data[12:14])), data: data}

	// Only the header's tracks are read; bytes after them stay as they are.
	for t, err := range midiTracks(data, offset, count) {
		if err != nil {
			return nil, err
		}

		name, err := t.decode()
		if err != nil {
			return nil, fmt.Errorf("track %d: %w", len(file.tracks), err)
		}

		t.instrument, _ = instrumentForTrack(name)

		if len(file.tracks) == 0 {
			file.tempos = t.tempos()
		}

		file.tracks = append(file.tracks, t)
	}

	return file, nil
}

// addGems adds an instrument's gems, keyed by difficulty, to its track, open ones inside Phase Shift open
// phrases. They go after the events on their tick; a gem past the end of the track is cut there.
func (f *midiFile) addGems(instrument string, gems map[string][]gem) error {
	t := f.track(instrument)
	if t == nil {
		return fmt.Errorf("no %s track", instrument)
	}

	added, err := t.gemEvents(gems)
	if err != nil || len(added) == 0 {
		return err
	}

	var items []midiItem

	next := 0

	for i, e := range t.events {
		endOfTrack := e.status == statusMetaEvent && e.meta == metaEndOfTrack

		for ; next < len(added) && (endOfTrack || added[next].tick < e.tick); next++ {
			a := added[next]
			a.tick = min(a.tick, e.tick)
			items = append(items, a)
		}

		items = append(items, midiItem{original: i, tick: e.tick})
	}

	items = append(items, added[next:]...)

	return f.replace(t, t.encode(items, false))
}

// gems returns an instrument's 5-fret gems by difficulty, in tick order; nil when it has no track, or opens
// marked for every difficulty or as [ENHANCED_OPENS] notes, which would be misread.
func (f *midiFile) gems(instrument string) map[string][]gem {
	t := f.track(instrument)
	if t == nil {
		return nil
	}

	for _, e := range t.events {
		index, _, open := openSysex(e)
		enhanced := e.status == statusMetaEvent && e.meta == metaText && strings.Contains(string(e.payload), "ENHANCED_OPENS")

		if open && int(index) >= len(Difficulties) || enhanced {
			return nil
		}
	}

	opens := t.openPhrases()
	gems := make(map[string][]gem)
	held := make(map[byte]uint32)

	addGem := func(key byte, start uint32, end uint32) {
		index, fret, ok := difficultyForKey(key, false)
		if !ok {
			return
		}

		difficulty := difficultyRanges[index].name
		g := gem{fret: int(fret), length: int(end - start), tick: int(start)}
		g.open = fret == 0 && slices.ContainsFunc(opens[difficulty], func(p [2]uint32) bool {
			return start >= p[0] && start < p[1]
		})

		gems[difficulty] = append(gems[difficulty], g)
	}

	for _, e := range t.events {
		if !e.note() {
			continue
		}

		// A note starting again before it ends ends there.
		if start, ok := held[e.data1]; ok {
			addGem(e.data1, start, e.tick)
			delete(held, e.data1)
		}

		if e.noteOn() {
			held[e.data1] = e.tick
		}
	}

	for key, start := range held {
		addGem(key, start, start)
	}

	for difficulty := range gems {
		slices.SortStableFunc(gems[difficulty], func(a gem, b gem) int { return cmp.Compare(a.tick, b.tick) })
	}

	return gems
}

// removeGems removes the gems, and Phase Shift open phrases, of an instrument's difficulties. The events
// after each removed run regain the delta and running status they had before addGems displaced them.
func (f *midiFile) removeGems(instrument string, difficulties []string) error {
	t := f.track(instrument)
	if t == nil {
		return nil
	}

	keys := make(map[byte]bool)
	sysex := make(map[byte]bool)

	for _, difficulty := range difficulties {
		low, high, ok := gemRange(difficulty)
		if !ok {
			return fmt.Errorf("unknown difficulty %q", difficulty)
		}

		for key := low; key <= high; key++ {
			keys[key] = true
		}

		sysex[byte(slices.Index(Difficulties, difficulty))] = true
	}

	removed := func(e midiEvent) bool {
		if e.note() {
			return keys[e.data1]
		}

		difficulty, _, ok := openSysex(e)

		return ok && sysex[difficulty]
	}

	var items []midiItem

	for i, e := range t.events {
		if !removed(e) {
			items = append(items, midiItem{original: i, tick: e.tick})
		}
	}

	if len(items) == len(t.events) {
		return nil
	}

	return f.replace(t, t.encode(items, t.usesRunningStatus(removed)))
}

// replace swaps a track's body for a new one and parses the result.
func (f *midiFile) replace(t *midiTrack, body []byte) error {
	data := make([]byte, 0, len(f.data)-len(t.body)+len(body))
	data = append(data, f.data[:t.start]...)
	data = append(data, midiTrackID...)
	data = binary.BigEndian.AppendUint32(data, uint32(len(body)))
	data = append(data, body...)
	data = append(data, f.data[t.start+midiTrackHdrSize+len(t.body):]...)

	parsed, err := parseMIDI(data)
	if err != nil {
		return fmt.Errorf("parse edited midi: %w", err)
	}

	*f = *parsed

	return nil
}

// track returns an instrument's track, or nil when it has none or more than one: the indexer merges
// duplicate tracks, so generating into one could chart a difficulty another already has.
func (f *midiFile) track(instrument string) *midiTrack {
	var found *midiTrack

	for i := range f.tracks {
		if f.tracks[i].instrument != instrument {
			continue
		}

		if found != nil {
			return nil
		}

		found = &f.tracks[i]
	}

	return found
}

// channel reports whether the event is a channel message, the only kind running status applies to.
func (e midiEvent) channel() bool {
	return e.status < statusSystem
}

// name returns a track name event's name; empty for any other event.
func (e midiEvent) name() string {
	if e.status != statusMetaEvent || e.meta != metaTrackName {
		return ""
	}

	return string(e.payload)
}

// note reports whether the event starts or ends a note.
func (e midiEvent) note() bool {
	msg := e.status & statusMask

	return e.channel() && (msg == msgNoteOn || msg == msgNoteOff)
}

// noteOn reports whether the event starts a note; a note-on with velocity 0 ends one.
func (e midiEvent) noteOn() bool {
	return e.status&statusMask == msgNoteOn && e.data2 > 0
}

// decode reads every event in the track, returning its name.
func (t *midiTrack) decode() (string, error) {
	var name string

	for e, err := range midiEvents(t.body) {
		if err != nil {
			return "", err
		}

		name = cmp.Or(name, e.name())
		t.events = append(t.events, e)
	}

	return name, nil
}

// encode writes the track's items. An original event keeps its bytes when it follows the original event
// before it; otherwise its delta is recomputed and its status written only where running status doesn't
// carry it. With collapse, an explicit status running status already carries is dropped: the track used
// running status before an edit made that status explicit.
func (t *midiTrack) encode(items []midiItem, collapse bool) []byte {
	out := make([]byte, 0, len(t.body)+len(items))
	previous := -1

	var running byte
	var lastTick uint32

	for _, it := range items {
		if it.status != 0 {
			out = appendVLQ(out, it.tick-lastTick)

			switch it.status {
			case statusSysExStart:
				running = 0
			case running:
			default:
				out, running = append(out, it.status), it.status
			}

			// No original event follows an added one unchanged.
			out = append(out, it.bytes...)
			lastTick, previous = it.tick, -2

			continue
		}

		e := t.events[it.original]

		switch {
		case it.original == previous+1:
			out = append(out, t.body[e.start:e.end]...)
		case !e.channel():
			out = append(appendVLQ(out, e.tick-lastTick), t.body[e.body:e.end]...)
		case e.implicit && running != e.status:
			out = append(append(appendVLQ(out, e.tick-lastTick), e.status), t.body[e.body:e.end]...)
		case !e.implicit && collapse && running == e.status:
			out = append(appendVLQ(out, e.tick-lastTick), t.body[e.body+1:e.end]...)
		default:
			out = append(appendVLQ(out, e.tick-lastTick), t.body[e.body:e.end]...)
		}

		running = 0
		if e.channel() {
			running = e.status
		}

		lastTick, previous = e.tick, it.original
	}

	return out
}

// gemEvents turns gems into the note and open phrase events that add them, in the order they go in.
func (t *midiTrack) gemEvents(gems map[string][]gem) ([]midiItem, error) {
	channel := byte(0)
	if i := slices.IndexFunc(t.events, midiEvent.note); i >= 0 {
		channel = t.events[i].status & msgChannelMask
	}

	var added []midiItem

	for difficulty, list := range gems {
		low, _, ok := gemRange(difficulty)
		if !ok {
			return nil, fmt.Errorf("unknown difficulty %q", difficulty)
		}

		index := byte(slices.Index(Difficulties, difficulty))

		for _, g := range list {
			start := uint32(g.tick)
			end := start + uint32(max(g.length, 1))
			key := low + byte(g.fret)

			if g.open {
				key = low
				added = append(added,
					midiItem{bytes: openSysexBytes(index, 1), rank: rankSysexOn, status: statusSysExStart, tick: start},
					midiItem{bytes: openSysexBytes(index, 0), rank: rankSysexOff, status: statusSysExStart, tick: end},
				)
			}

			added = append(added,
				midiItem{bytes: []byte{key, gemVelocity}, rank: rankNoteOn, status: msgNoteOn | channel, tick: start},
				midiItem{bytes: []byte{key, 0}, rank: rankNoteOff, status: msgNoteOff | channel, tick: end},
			)
		}
	}

	slices.SortStableFunc(added, func(a midiItem, b midiItem) int {
		return cmp.Or(cmp.Compare(a.tick, b.tick), cmp.Compare(a.rank, b.rank), cmp.Compare(a.bytes[0], b.bytes[0]))
	})

	return added, nil
}

// openPhrases returns each difficulty's Phase Shift open phrases as [start, end) ticks.
func (t *midiTrack) openPhrases() map[string][][2]uint32 {
	phrases := make(map[string][][2]uint32)
	starts := make(map[string]uint32)

	for _, e := range t.events {
		index, on, ok := openSysex(e)
		if !ok {
			continue
		}

		// A phrase for every difficulty (0xFF) makes gems give up on the track.
		if int(index) >= len(Difficulties) {
			continue
		}

		difficulty := Difficulties[index]
		start, open := starts[difficulty]

		switch {
		case on && !open:
			starts[difficulty] = e.tick
		case !on && open:
			phrases[difficulty] = append(phrases[difficulty], [2]uint32{start, e.tick})
			delete(starts, difficulty)
		}
	}

	for difficulty, start := range starts {
		phrases[difficulty] = append(phrases[difficulty], [2]uint32{start, ^uint32(0)})
	}

	return phrases
}

// tempos returns the track's tempo changes.
func (t *midiTrack) tempos() []midiTempo {
	var tempos []midiTempo

	for _, e := range t.events {
		if e.status == statusMetaEvent && e.meta == metaTempo && len(e.payload) == 3 {
			micros := int(e.payload[0])<<16 | int(e.payload[1])<<8 | int(e.payload[2])
			tempos = append(tempos, midiTempo{microsPerBeat: micros, tick: int(e.tick)})
		}
	}

	return tempos
}

// usesRunningStatus reports whether the track's writer leaves out statuses running status carries: no
// event that stays, after one that stays, spells out a status running status already carries. Events
// after removed ones don't count, since adding events made some of their statuses explicit.
func (t *midiTrack) usesRunningStatus(removed func(midiEvent) bool) bool {
	var running byte

	for i, e := range t.events {
		kept := !removed(e) && (i == 0 || !removed(t.events[i-1]))
		if kept && e.channel() && !e.implicit && e.status == running {
			return false
		}

		running = 0
		if e.channel() {
			running = e.status
		}
	}

	return true
}

// appendNoteSequences appends a track's note-ons to its instrument's events by difficulty, as
// midiSequences records them, up to the first event it can't decode. Notes gather by difficulty index
// and reach the map once per track: per-note map lookups would dominate a library scan.
func appendNoteSequences(events map[string]map[string][]byte, instrument string, body []byte) {
	ghl := strings.HasPrefix(instrument, "GHL")
	byDifficulty := make([][]byte, len(difficultyRanges))

	for e, err := range midiEvents(body) {
		if err != nil {
			break
		}

		if !e.noteOn() {
			continue
		}

		if index, relative, ok := difficultyForKey(e.data1, ghl); ok {
			byDifficulty[index] = append(binary.BigEndian.AppendUint32(byDifficulty[index], e.tick), relative, e.data2)
		}
	}

	for index, data := range byDifficulty {
		if len(data) == 0 {
			continue
		}

		if events[instrument] == nil {
			events[instrument] = make(map[string][]byte)
		}

		difficulty := difficultyRanges[index].name
		events[instrument][difficulty] = append(events[instrument][difficulty], data...)
	}
}

// appendVLQ appends a variable-length quantity in its shortest form.
func appendVLQ(dst []byte, value uint32) []byte {
	var groups [vlqMaxBytes + 1]byte

	n := len(groups) - 1
	groups[n] = byte(value & 0x7F)

	for value >>= 7; value > 0; value >>= 7 {
		n--
		groups[n] = byte(value&0x7F) | 0x80
	}

	return append(dst, groups[n:]...)
}

// decodeEvent decodes the event at pos of a track body, given the tick and running status before it,
// returning it and the running status after it.
func decodeEvent(body []byte, pos int, tick uint32, running byte) (midiEvent, byte, error) {
	e := midiEvent{start: pos}

	delta, pos, err := readVLQ(body, pos)
	if err != nil {
		return e, 0, err
	}

	e.tick, e.body = tick+delta, pos

	if pos >= len(body) {
		return e, 0, errTruncated
	}

	status := body[pos]

	switch {
	case status == statusMetaEvent:
		if pos+1 >= len(body) {
			return e, 0, errTruncated
		}

		e.meta = body[pos+1]

		if e.payload, pos, err = readPayload(body, pos+2); err != nil {
			return e, 0, err
		}

		e.status, running = status, 0
	case status == statusSysExStart || status == statusSysExEnd:
		if e.payload, pos, err = readPayload(body, pos+1); err != nil {
			return e, 0, err
		}

		e.status, running = status, 0
	case status >= statusSystem:
		return e, 0, errSystemMessage
	default:
		if status < msgNoteOff {
			if running == 0 {
				return e, 0, errNoRunningStatus
			}

			e.implicit, status = true, running
		} else {
			pos++
		}

		e.status, running = status, status

		size := 2
		if msg := status & statusMask; msg == msgProgramChange || msg == msgChannelPressure {
			size = 1
		}

		if pos+size > len(body) {
			return e, 0, errTruncated
		}

		e.data1 = body[pos]
		if size == 2 {
			e.data2 = body[pos+1]
		}

		pos += size
	}

	e.end = pos

	return e, running, nil
}

// difficultyForKey maps a note number to its difficulty, as an index into difficultyRanges, and the gem's
// position within it. A GHL difficulty starts two notes lower, with its open and W1 lanes.
func difficultyForKey(key byte, ghl bool) (int, byte, bool) {
	for i, r := range difficultyRanges {
		low := r.min
		if ghl {
			low -= 2
		}

		if key >= low && key <= r.max {
			return i, key - low, true
		}
	}

	return 0, 0, false
}

// gemRange returns the notes a difficulty's 5-fret gems use.
func gemRange(difficulty string) (byte, byte, bool) {
	for _, r := range difficultyRanges {
		if r.name == difficulty {
			return r.min, r.max, true
		}
	}

	return 0, 0, false
}

// midiEvents yields a track body's events in order, ending with an error at the first one it can't decode.
func midiEvents(body []byte) iter.Seq2[midiEvent, error] {
	return func(yield func(midiEvent, error) bool) {
		var e midiEvent
		var err error
		var running byte

		for pos := 0; pos < len(body); pos = e.end {
			if e, running, err = decodeEvent(body, pos, e.tick, running); err != nil {
				yield(midiEvent{}, err)

				return
			}

			if !yield(e, nil) {
				return
			}
		}
	}
}

// midiHeader checks a Standard MIDI File's header, returning its track count and where its first chunk
// starts.
func midiHeader(data []byte) (uint16, int, error) {
	if len(data) < midiHeaderSize || string(data[:4]) != midiHeaderID {
		return 0, 0, errNotMIDI
	}

	headerLen := int(binary.BigEndian.Uint32(data[4:8]))
	if headerLen < midiHeaderBodySize || 8+headerLen > len(data) {
		return 0, 0, errTruncated
	}

	return binary.BigEndian.Uint16(data[10:12]), 8 + headerLen, nil
}

// midiTracks yields the count tracks of a file from its chunk at offset, skipping chunks of other types,
// which don't count as tracks. A chunk running past the end of data ends the walk with errTruncated, a
// track then coming clipped to the data, so a lenient reader can still use what it holds.
func midiTracks(data []byte, offset int, count uint16) iter.Seq2[midiTrack, error] {
	return func(yield func(midiTrack, error) bool) {
		for count > 0 && offset < len(data) {
			if offset+midiTrackHdrSize > len(data) {
				yield(midiTrack{}, errTruncated)

				return
			}

			bodyStart := offset + midiTrackHdrSize
			bodyEnd := bodyStart + int(binary.BigEndian.Uint32(data[offset+4:offset+8]))
			isTrack := string(data[offset:offset+4]) == midiTrackID

			if bodyEnd > len(data) {
				var clipped midiTrack
				if isTrack {
					clipped = midiTrack{body: data[bodyStart:], start: offset}
				}

				yield(clipped, errTruncated)

				return
			}

			start := offset
			offset = bodyEnd

			if !isTrack {
				continue
			}

			count--

			if !yield(midiTrack{body: data[bodyStart:bodyEnd], start: start}, nil) {
				return
			}
		}
	}
}

// openSysex reports whether an event is a Phase Shift open phrase marker, with its difficulty index and
// whether it starts the phrase.
func openSysex(e midiEvent) (byte, bool, bool) {
	p := e.payload
	if e.status != statusSysExStart || len(p) != len(psSysex)+4 || string(p[:len(psSysex)]) != string(psSysex) ||
		p[len(psSysex)+1] != sysexOpen || p[len(p)-1] != statusSysExEnd {
		return 0, false, false
	}

	return p[len(psSysex)], p[len(psSysex)+2] == 1, true
}

// openSysexBytes returns a Phase Shift open phrase marker from its status byte.
func openSysexBytes(index byte, on byte) []byte {
	payload := append(append([]byte{}, psSysex...), index, sysexOpen, on, statusSysExEnd)

	return append([]byte{statusSysExStart, byte(len(payload))}, payload...)
}

// readPayload reads a length-prefixed payload at pos, returning it and the position after it.
func readPayload(body []byte, pos int) ([]byte, int, error) {
	length, pos, err := readVLQ(body, pos)
	if err != nil {
		return nil, 0, err
	}

	if uint64(pos)+uint64(length) > uint64(len(body)) {
		return nil, 0, errTruncated
	}

	end := pos + int(length)

	return body[pos:end], end, nil
}

// readVLQ reads a variable-length quantity at pos, returning it and the position after it.
func readVLQ(body []byte, pos int) (uint32, int, error) {
	var value uint32

	for range vlqMaxBytes {
		if pos >= len(body) {
			return 0, 0, errTruncated
		}

		b := body[pos]
		pos++
		value = value<<7 | uint32(b&0x7F)

		if b < 0x80 {
			return value, pos, nil
		}
	}

	return 0, 0, errVLQTooLong
}

// trackName returns a track's name, decoding no further than its first non-empty track name event.
func trackName(body []byte) string {
	for e, err := range midiEvents(body) {
		if err != nil {
			break
		}

		if name := e.name(); name != "" {
			return name
		}
	}

	return ""
}
