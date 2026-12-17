package notes

import (
	"cmp"
	"math"
	"slices"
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
		name: difficultyHard, lanes: lanesFull, maxChord: maxChord, maxSpan: hardMaxSpan, minGap: hardMinGap,
		bursts: []burst{{hardBurstGap, maxBurst, false}, {hardStreamGap, hardStreamBurst, true}}, susGap: shortSusGap,
	},
	{
		name: difficultyMedium, lanes: lanesMedium, maxChord: maxChord, maxSpan: mediumMaxSpan, minGap: mediumMinGap,
		bursts: []burst{{mediumBurstGap, maxBurst, false}}, susGap: shortSusGap, opensToGreen: true,
	},
	{
		name: difficultyEasy, lanes: lanesEasy, maxChord: 1, minGap: easyMinGap,
		bursts: []burst{{easyBurstGap, maxBurst, false}}, susGap: longSusGap, opensToGreen: true,
	},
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
func (d difficulty) reduce(expert []chord, tm *timing) []chord {
	keep := d.thin(expert, tm)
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

	d.trimSustains(out, tm.resolution)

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
func (d difficulty) thin(chords []chord, tm *timing) []bool {
	secs := make([]float64, len(chords))
	order := make([]int, len(chords))

	for i, c := range chords {
		secs[i] = tm.seconds(c.tick)
		order[i] = i
	}

	slices.SortStableFunc(order, func(a int, b int) int {
		return cmp.Compare(placeRank(chords, b, tm.resolution), placeRank(chords, a, tm.resolution))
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

// timing is a part's tempo map and resolution, to time its ticks in seconds.
type timing struct {
	resolution int
	tempos     []tempo
}

// seconds converts a tick to its time in the song.
func (tm *timing) seconds(tick int) float64 {
	// The comparison never reports equal, so the result is the first tempo after tick.
	i, _ := slices.BinarySearchFunc(tm.tempos, tick, func(t tempo, tick int) int {
		if t.tick > tick {
			return 1
		}

		return -1
	})
	i--
	t := tm.tempos[max(i, 0)]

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

// sortChords puts chords in tick order with their lanes ascending and deduplicated. A 5-fret open note can't
// be part of a chord, so one charted alongside frets gives way to them.
func sortChords(chords []chord) []chord {
	for i := range chords {
		slices.Sort(chords[i].frets)
		chords[i].frets = slices.Compact(chords[i].frets)
		chords[i].open = chords[i].open && len(chords[i].frets) == 0
	}

	slices.SortStableFunc(chords, func(a chord, b chord) int { return cmp.Compare(a.tick, b.tick) })

	return chords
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

// appendTempo adds a tempo change at tick to a tempo map, replacing the last segment's speed when it
// starts on the same tick.
func appendTempo(tempos []tempo, tick int, secsPerTick float64) []tempo {
	last := tempos[len(tempos)-1]
	if tick == last.tick {
		tempos[len(tempos)-1].secsPerTick = secsPerTick

		return tempos
	}

	return append(tempos, tempo{tick: tick, start: last.start + float64(tick-last.tick)*last.secsPerTick, secsPerTick: secsPerTick})
}
