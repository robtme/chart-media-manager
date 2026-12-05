package chart

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// fretTap and fretOpen are the .chart note frets beyond the five lanes.
const (
	fretTap  = 6
	fretOpen = 7
)

const (
	beatsPerMeasure   = 4
	bpmScale          = 1000 // B events store beats per minute * 1000.
	defaultBPM        = 120
	defaultResolution = 192
	gapTolerance      = 1e-6 // Seconds.
	hardMaxSpan       = 3
	lanesEasy         = 3
	lanesFull         = 5
	lanesMedium       = 4
	maxChord          = 2
	mediumMaxSpan     = 2
	minSweepRun       = 4
	noteFields        = 5  // "tick = N fret sustain".
	quarterStrength   = -2 // beatStrength of a quarter note: a measure's downbeat is 0, a half note -1.
	secondsInMin      = 60
)

// The gaps below are seconds between notes, fitted to official Harmonix reductions; Neversoft's run
// denser. Hard's second burst thins long 8th-note streams to Harmonix's density: it keeps about 83% of
// an 8th-based Expert.
const (
	hardMinGap      = 0.1
	hardBurstGap    = 0.15
	hardStreamGap   = 0.25
	hardStreamBurst = 3
	mediumMinGap    = 0.25
	mediumBurstGap  = 0.3
	easyMinGap      = 0.5
	easyBurstGap    = 0.6
	maxBurst        = 2
	shortSusGap     = 0.25 // beats
	longSusGap      = 0.5  // beats
	minSustainBeats = 0.5
)

// lowerDifficulties are the sections Reduce generates, from the hardest.
var lowerDifficulties = []difficulty{
	{
		name: "Hard", lanes: lanesFull, maxChord: maxChord, maxSpan: hardMaxSpan, minGap: hardMinGap,
		bursts: []burst{{hardBurstGap, maxBurst, false}, {hardStreamGap, hardStreamBurst, true}}, susGap: shortSusGap,
	},
	{
		name: "Medium", lanes: lanesMedium, maxChord: maxChord, maxSpan: mediumMaxSpan, minGap: mediumMinGap,
		bursts: []burst{{mediumBurstGap, maxBurst, false}}, susGap: shortSusGap, opensToGreen: true,
	},
	{
		name: "Easy", lanes: lanesEasy, maxChord: 1, minGap: easyMinGap,
		bursts: []burst{{easyBurstGap, maxBurst, false}}, susGap: longSusGap, opensToGreen: true,
	},
}

// Reduce generates the Hard, Medium and Easy sections a 5-fret instrument lacks from its Expert notes.
// It returns data with the new sections appended, leaving every original byte in place, and their
// names. Sections that exist, even without notes, are never touched.
func Reduce(data []byte) ([]byte, []string, error) {
	parsed, err := parse(data)
	if err != nil {
		return nil, nil, err
	}

	newline := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		newline = "\r\n"
	}

	var added []string
	var out strings.Builder

	for _, inst := range instruments {
		if !Reducible(inst) {
			continue
		}

		chords, others := parseNotes(parsed.sections["Expert"+inst])
		if len(chords) == 0 {
			continue
		}

		for _, diff := range lowerDifficulties {
			name := diff.name + inst
			if _, exists := parsed.sections[name]; exists {
				continue
			}

			writeSection(&out, name, diff.reduce(chords, parsed), others, newline)
			added = append(added, name)
		}
	}

	if len(added) == 0 {
		return data, nil, nil
	}

	// A chart without a trailing newline keeps that shape, so RemoveSections can restore it byte for byte.
	result := slices.Clip(data)
	sections := out.String()

	if len(result) > 0 && result[len(result)-1] != '\n' {
		result = append(result, newline...)
		sections = strings.TrimSuffix(sections, newline)
	}

	return append(result, sections...), added, nil
}

// Reducible reports whether Reduce generates difficulties for an instrument: 5-fret parts only.
func Reducible(inst string) bool {
	return inst != "Drums" && !strings.HasPrefix(inst, "GHL")
}

// RemoveSections returns data without the named sections, header through closing brace, leaving every
// other byte in place: what Reduce appended can be taken back out.
func RemoveSections(data []byte, names []string) []byte {
	out := make([]byte, 0, len(data))
	skipping := false
	unterminated := len(data) > 0 && data[len(data)-1] != '\n'

	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n') + 1
		if end == 0 {
			end = len(data)
		}

		line := data[:end]
		data = data[end:]
		trimmed := strings.TrimSpace(strings.TrimPrefix(string(line), "\ufeff"))

		switch {
		case skipping:
			skipping = trimmed != "}"
		case strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") && slices.Contains(names, trimmed[1:len(trimmed)-1]):
			skipping = true
		default:
			out = append(out, line...)
		}
	}

	// Reduce separated its sections from an unterminated chart with a newline; that goes with them.
	if unterminated {
		out = bytes.TrimSuffix(out, []byte("\n"))
		out = bytes.TrimSuffix(out, []byte("\r"))
	}

	return out
}

// burst allows at most max notes in a row closer than gap seconds. With sparesSweeps it leaves notes
// inside sweeps alone: thinning a sweep's steady notes chops it into what reads as random lanes.
type burst struct {
	gap          float64
	max          int
	sparesSweeps bool
}

// chord is the notes sharing one tick. Per-fret sustains collapse to the longest.
type chord struct {
	frets   []int // Ascending lanes 0-4; empty for an open note.
	open    bool
	sustain int
	tap     bool
	tick    int
}

// difficulty is how a lower difficulty is reduced from Expert. Gaps are in seconds so a fast song thins
// out more than a slow one with the same rhythm.
type difficulty struct {
	// bursts cap runs of fast notes.
	bursts   []burst
	lanes    int
	maxChord int
	// maxSpan is how many lanes apart a chord's outer notes may be; official Hard never pairs green
	// with orange, and Medium stays within three lanes.
	maxSpan int
	// minGap is the closest two notes may be.
	minGap float64
	name   string
	// opensToGreen plays open notes as green; official Medium mostly and Easy always do.
	opensToGreen bool
	// susGap is how many beats a sustain must end before the next note, leaving time to let go.
	susGap float64
}

// capChord keeps a chord's outer notes, or its root (lowest) when only one fits; hand-charted
// reductions match the root more often than the top note.
func (d difficulty) capChord(frets []int) []int {
	switch {
	case len(frets) <= d.maxChord:
		return frets
	case d.maxChord == 1:
		return frets[:1]
	default:
		return []int{frets[0], frets[len(frets)-1]}
	}
}

// mapChord fits a chord's notes into the difficulty's lanes, spreading any squeezed onto one lane so it
// stays a chord and pulling the bottom note up when it's wider than maxSpan (G+O becomes R+O on Hard,
// as Harmonix does). A lone note follows the line, per mapLane.
func (d difficulty) mapChord(frets []int, prevFret int, prevLane int) []int {
	if len(frets) == 1 {
		return []int{d.mapLane(frets[0], prevFret, prevLane)}
	}

	lanes := make([]int, len(frets))
	for i, f := range frets {
		lanes[i] = d.mapLane(f, -1, -1)
		if i > 0 && lanes[i] <= lanes[i-1] {
			lanes[i] = lanes[i-1] + 1
		}
	}

	if over := lanes[len(lanes)-1] - (d.lanes - 1); over > 0 {
		for i := range lanes {
			lanes[i] -= over
		}
	}

	if top := lanes[len(lanes)-1]; top-lanes[0] > d.maxSpan {
		lanes[0] = top - d.maxSpan
	}

	return lanes
}

// mapLane fits an Expert lane into the difficulty's lanes proportionally, as official reductions do: green
// stays green and orange becomes the top lane. Between the two nearest lanes it picks the one that
// moves the way Expert does from the previous note.
func (d difficulty) mapLane(fret int, prevFret int, prevLane int) int {
	x := float64(fret*(d.lanes-1)) / (lanesFull - 1)
	nearest := int(math.Round(x))

	if prevFret < 0 {
		return nearest
	}

	want := cmp.Compare(fret, prevFret)

	for _, lane := range []int{nearest, int(math.Floor(x)) + int(math.Ceil(x)) - nearest} {
		if cmp.Compare(lane, prevLane) == want {
			return lane
		}
	}

	// Neither fits, so step past the previous lane rather than merge two Expert lanes into one.
	if step := prevLane + want; want != 0 && step >= 0 && step < d.lanes && math.Abs(float64(step)-x) <= 1 {
		return step
	}

	return nearest
}

// reduce derives the difficulty from Expert's chords: thinned, re-laned and with sustains trimmed.
func (d difficulty) reduce(expert []chord, p *parsedChart) []chord {
	keep := d.thin(expert, p)
	swept := d.sweep(expert, keep)

	var out []chord

	// The previous note's Expert lane and reduced lane, which lane picks follow; -1 after an open note.
	prevFret := -1
	prevLane := -1

	for i, c := range expert {
		if !keep[i] {
			continue
		}

		root := -1
		if len(c.frets) > 0 {
			root = c.frets[0]
		}

		switch lane, ok := swept[i]; {
		case ok:
			c.frets = []int{lane}
		case c.open && d.opensToGreen:
			c.open, c.frets = false, []int{0}
		case c.open:
			c.frets = nil
		default:
			c.frets = d.mapChord(d.capChord(c.frets), prevFret, prevLane)
		}

		prevFret, prevLane = -1, -1
		if root >= 0 && len(c.frets) > 0 {
			prevFret, prevLane = root, c.frets[0]
		}

		out = append(out, c)
	}

	d.trimSustains(out, p.resolution)

	return out
}

// sweep re-lanes notes kept from thinned back-to-back runs so the line still sweeps, a lane per note,
// bouncing off the outer lanes. Sampling every other note reads as random. A lone run keeps its lanes.
func (d difficulty) sweep(chords []chord, keep []bool) map[int]int {
	runAt := make(map[int]run)
	thinned := make(map[run]bool)
	runs := sweepRuns(chords)

	// A run's turning note also starts the next one, which it's filed under.
	for k, r := range runs {
		chained := k > 0 && runs[k-1].end >= r.start-1 || k < len(runs)-1 && runs[k+1].start <= r.end+1
		if !chained {
			continue
		}

		for i := r.start; i <= r.end; i++ {
			if keep[i] {
				runAt[i] = r
			} else {
				thinned[r] = true
			}
		}
	}

	lanes := make(map[int]int)
	dir := 0
	prev := 0

	for i := range chords {
		r, ok := runAt[i]

		switch {
		case !keep[i]:
			continue
		case !ok || !thinned[r]:
			dir = 0

			continue
		}

		lane := d.mapLane(chords[i].frets[0], -1, -1)

		if dir == 0 {
			dir = r.dir
		} else if lane = prev + dir; lane < 0 || lane >= d.lanes {
			dir = -dir
			lane = prev + dir
		}

		lanes[i], prev = lane, lane
	}

	return lanes
}

// thin picks the notes to keep, at least minGap apart, placing those on stronger beats first so a
// reduced part stays on the beat instead of following whichever note came first.
func (d difficulty) thin(chords []chord, p *parsedChart) []bool {
	secs := make([]float64, len(chords))
	order := make([]int, len(chords))

	for i, c := range chords {
		secs[i] = p.seconds(c.tick)
		order[i] = i
	}

	slices.SortStableFunc(order, func(a int, b int) int {
		return cmp.Compare(placeRank(chords, b, p.resolution), placeRank(chords, a, p.resolution))
	})

	inSweep := make([]bool, len(chords))
	for _, r := range sweepRuns(chords) {
		for i := r.start; i <= r.end; i++ {
			inSweep[i] = true
		}
	}

	keep := make([]bool, len(chords))

	for _, i := range order {
		keep[i] = !keptWithin(keep, secs, i, d.minGap)
		for _, b := range d.bursts {
			spared := b.sparesSweeps && inSweep[i]
			if keep[i] && !spared && burstLen(keep, secs, i, b.gap) > b.max {
				keep[i] = false
			}
		}
	}

	return keep
}

// trimSustains ends each sustain susGap beats before the next note, as Harmonix does, dropping any
// left shorter than minSustainBeats. Expert's own gap may be far shorter, its next note having gone.
func (d difficulty) trimSustains(chords []chord, resolution int) {
	for i := range len(chords) - 1 {
		c := &chords[i]
		limit := chords[i+1].tick - int(d.susGap*float64(resolution)) - c.tick

		if c.sustain > limit {
			c.sustain = limit
		}

		if float64(c.sustain) < minSustainBeats*float64(resolution) {
			c.sustain = 0
		}
	}
}

// event is any other line in a section, such as star power or a solo marker.
type event struct {
	line string
	tick int
}

// parsedChart is a chart split into its sections, with the tempo map to time them.
type parsedChart struct {
	sections   map[string][]string
	tempos     []tempo
	resolution int
}

// seconds converts a tick to its time in the song.
func (p *parsedChart) seconds(tick int) float64 {
	// The comparison never reports equal, so the result is the first tempo after tick.
	i, _ := slices.BinarySearchFunc(p.tempos, tick, func(t tempo, tick int) int {
		if t.tick > tick {
			return 1
		}

		return -1
	})
	i--
	t := p.tempos[max(i, 0)]

	return t.start + float64(tick-t.tick)*t.secsPerTick
}

// run is a sweep: notes stepping one lane at a time in one direction (dir, 1 or -1).
type run struct {
	start int
	end   int
	dir   int
}

// tempo is a stretch of ticks at one speed; start is the second its first tick falls on.
type tempo struct {
	tick        int
	start       float64
	secsPerTick float64
}

// beatStrength ranks the beat a tick falls on: a 4/4 measure's downbeat highest, then half, quarter
// and eighth notes and so on.
func beatStrength(tick int, resolution int) int {
	strength := 0

	for div := resolution * beatsPerMeasure; div > 0 && tick%div != 0; div /= 2 {
		strength--
	}

	return strength
}

// burstLen counts the kept notes chained to i by gaps under gap, i included.
func burstLen(keep []bool, secs []float64, i int, gap float64) int {
	n := 1

	for last, j := i, i-1; j >= 0 && closer(secs[j], secs[last], gap); j-- {
		if keep[j] {
			n, last = n+1, j
		}
	}

	for last, j := i, i+1; j < len(secs) && closer(secs[last], secs[j], gap); j++ {
		if keep[j] {
			n, last = n+1, j
		}
	}

	return n
}

// closer reports whether two times, earlier first, are less than gap seconds apart. The tolerance stops
// rounding from splitting notes exactly gap apart, a 16th at 150 BPM against a 0.1s gap, either way.
func closer(earlier float64, later float64, gap float64) bool {
	return later-earlier < gap-gapTolerance
}

// keptWithin reports whether a kept note lies less than gap seconds from note i.
func keptWithin(keep []bool, secs []float64, i int, gap float64) bool {
	for j := i - 1; j >= 0 && closer(secs[j], secs[i], gap); j-- {
		if keep[j] {
			return true
		}
	}

	for j := i + 1; j < len(secs) && closer(secs[i], secs[j], gap); j++ {
		if keep[j] {
			return true
		}
	}

	return false
}

// laneStep is 1 or -1 when chords i and i+1 are single notes a lane apart, else 0.
func laneStep(chords []chord, i int) int {
	a, b := chords[i], chords[i+1]
	if len(a.frets) != 1 || len(b.frets) != 1 || a.open || b.open {
		return 0
	}

	if d := b.frets[0] - a.frets[0]; d == 1 || d == -1 {
		return d
	}

	return 0
}

// parse splits a chart into sections, pulling out its resolution and tempo changes.
func parse(data []byte) (*parsedChart, error) {
	parsed := &parsedChart{sections: make(map[string][]string), resolution: defaultResolution}
	scanner := newScanner(bytes.NewReader(data))

	var section string
	var bpms []event

	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			if _, ok := parsed.sections[section]; !ok {
				parsed.sections[section] = nil
			}

			continue
		}

		if line == "{" || line == "}" || line == "" {
			continue
		}

		fields := strings.Fields(line)

		switch {
		case section == "Song" && len(fields) >= 3 && fields[0] == "Resolution":
			if res, err := strconv.Atoi(fields[2]); err == nil && res > 0 {
				parsed.resolution = res
			}
		case section == "SyncTrack" && len(fields) >= 4 && fields[2] == "B":
			if tick, err := strconv.Atoi(fields[0]); err == nil {
				bpms = append(bpms, event{tick: tick, line: fields[3]})
			}
		default:
			parsed.sections[section] = append(parsed.sections[section], line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read chart: %w", err)
	}

	parsed.tempos = tempoMap(bpms, parsed.resolution)

	return parsed, nil
}

// parseNotes groups a section's note events into chords by tick, keeping its other events as lines.
// Forced flags are dropped: removing notes changes which notes are natural HOPOs, so a flip would
// land on the wrong ones.
func parseNotes(lines []string) ([]chord, []event) {
	var chords []chord
	var others []event

	byTick := make(map[int]int)

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[1] != "=" {
			continue
		}

		tick, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}

		if fields[2] != "N" {
			others = append(others, event{tick: tick, line: line})

			continue
		}

		if len(fields) < noteFields {
			continue
		}

		fret, err1 := strconv.Atoi(fields[3])
		sustain, err2 := strconv.Atoi(fields[4])

		if err1 != nil || err2 != nil {
			continue
		}

		i, ok := byTick[tick]
		if !ok {
			i = len(chords)
			byTick[tick] = i
			chords = append(chords, chord{tick: tick})
		}

		c := &chords[i]

		switch {
		case fret >= 0 && fret < lanesFull:
			c.frets = append(c.frets, fret)
		case fret == fretOpen:
			c.open = true
		case fret == fretTap:
			c.tap = true
		default:
			continue
		}

		c.sustain = max(c.sustain, sustain)
	}

	chords = slices.DeleteFunc(chords, func(c chord) bool { return len(c.frets) == 0 && !c.open })
	for i := range chords {
		slices.Sort(chords[i].frets)
		chords[i].frets = slices.Compact(chords[i].frets)
		// A 5-fret open note can't be part of a chord, so one charted alongside frets gives way to them.
		chords[i].open = chords[i].open && len(chords[i].frets) == 0
	}

	slices.SortStableFunc(chords, func(a chord, b chord) int { return cmp.Compare(a.tick, b.tick) })

	return chords, others
}

// placeRank orders notes for thinning: by beatStrength, except that a run's last note (up to an 8th after
// the note before it, followed by a gap at least twice as long) ranks with quarter notes wherever it
// falls. Dropping it ends the phrase a note early; ranked so, it's kept about as often as official
// charts keep it.
func placeRank(chords []chord, i int, resolution int) int {
	strength := beatStrength(chords[i].tick, resolution)
	if i == 0 || i == len(chords)-1 {
		return strength
	}

	if before, after := chords[i].tick-chords[i-1].tick, chords[i+1].tick-chords[i].tick; before <= resolution/2 && after >= 2*before {
		return max(strength, quarterStrength)
	}

	return strength
}

// sweepRuns finds runs of at least minSweepRun single notes stepping one lane at a time one way.
func sweepRuns(chords []chord) []run {
	var runs []run

	for i := 0; i < len(chords)-1; {
		dir := laneStep(chords, i)
		if dir == 0 {
			i++

			continue
		}

		end := i + 1
		for end < len(chords)-1 && laneStep(chords, end) == dir {
			end++
		}

		if end-i+1 >= minSweepRun {
			runs = append(runs, run{start: i, end: end, dir: dir})
		}

		i = end
	}

	return runs
}

// tempoMap turns B events into segments for converting ticks to seconds.
func tempoMap(bpms []event, resolution int) []tempo {
	slices.SortStableFunc(bpms, func(a event, b event) int { return cmp.Compare(a.tick, b.tick) })

	tempos := []tempo{{secsPerTick: secondsInMin / (defaultBPM * float64(resolution))}}

	for _, b := range bpms {
		milliBPM, err := strconv.Atoi(b.line)
		if err != nil || milliBPM <= 0 {
			continue
		}

		last := tempos[len(tempos)-1]
		start := last.start + float64(b.tick-last.tick)*last.secsPerTick
		secsPerTick := secondsInMin * bpmScale / (float64(milliBPM) * float64(resolution))

		if b.tick == last.tick {
			tempos[len(tempos)-1].secsPerTick = secsPerTick
		} else {
			tempos = append(tempos, tempo{tick: b.tick, start: start, secsPerTick: secsPerTick})
		}
	}

	return tempos
}

// writeSection appends a section made of chords and the other events, in tick order.
func writeSection(out *strings.Builder, name string, chords []chord, others []event, newline string) {
	lines := make([]event, 0, len(chords)+len(others))

	for _, c := range chords {
		if c.open {
			lines = append(lines, event{tick: c.tick, line: fmt.Sprintf("%d = N %d %d", c.tick, fretOpen, c.sustain)})
		}

		for _, f := range c.frets {
			lines = append(lines, event{tick: c.tick, line: fmt.Sprintf("%d = N %d %d", c.tick, f, c.sustain)})
		}

		if c.tap {
			lines = append(lines, event{tick: c.tick, line: fmt.Sprintf("%d = N %d 0", c.tick, fretTap)})
		}
	}

	lines = append(lines, others...)
	slices.SortStableFunc(lines, func(a event, b event) int { return cmp.Compare(a.tick, b.tick) })

	out.WriteString("[" + name + "]" + newline + "{" + newline)

	for _, e := range lines {
		out.WriteString("  " + e.line + newline)
	}

	out.WriteString("}" + newline)
}
