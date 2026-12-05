package chart

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// expertOnly is a 120 BPM chart: a 3-note chord, a 16th-note run up the neck, a tapped open note and
// star power, with Medium already charted.
const expertOnly = "\ufeff[Song]\r\n{\r\n  Resolution = 192\r\n}\r\n[SyncTrack]\r\n{\r\n  0 = B 120000\r\n}\r\n" +
	"[ExpertSingle]\r\n{\r\n" +
	"  0 = N 0 0\r\n  0 = N 1 0\r\n  0 = N 2 0\r\n" +
	"  48 = N 1 0\r\n  48 = N 5 0\r\n" +
	"  96 = N 2 0\r\n  144 = N 3 0\r\n  192 = N 4 96\r\n  240 = N 3 0\r\n" +
	"  384 = N 7 0\r\n  384 = N 6 0\r\n" +
	"  0 = S 2 384\r\n}\r\n" +
	"[MediumSingle]\r\n{\r\n  0 = N 0 0\r\n}\r\n"

func TestReduce(t *testing.T) {
	out, added, err := Reduce([]byte(expertOnly))
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(added, []string{"HardSingle", "EasySingle"}) {
		t.Fatalf("added = %v, want only the missing HardSingle and EasySingle", added)
	}

	if !bytes.HasPrefix(out, []byte(expertOnly)) {
		t.Fatal("the original chart must be kept byte for byte")
	}

	if appended := string(out[len(expertOnly):]); strings.Count(appended, "\n") != strings.Count(appended, "\r\n") {
		t.Error("added sections must use the chart's line endings")
	}

	p, err := parse(out)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		section string
		want    []chord
	}{
		{
			// 16ths (0.125s) come in bursts of at most two, the run still reaching orange; chords keep
			// their outer notes, forced flags go and open notes stay. Orange's sustain would run into
			// the next note, so it's trimmed away.
			section: "HardSingle",
			want: []chord{
				{tick: 0, frets: []int{0, 2}},
				{tick: 96, frets: []int{2}},
				{tick: 192, frets: []int{4}},
				{tick: 240, frets: []int{3}},
				{tick: 384, open: true, tap: true},
			},
		},
		{
			// Half notes, the chord's root, and the open note played as green.
			section: "EasySingle",
			want:    []chord{{tick: 0, frets: []int{0}}, {tick: 384, frets: []int{0}, tap: true}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.section, func(t *testing.T) {
			got, others := parseNotes(p.sections[tt.section])
			if !slices.EqualFunc(got, tt.want, func(a chord, b chord) bool {
				return a.tick == b.tick && slices.Equal(a.frets, b.frets) && a.sustain == b.sustain && a.open == b.open && a.tap == b.tap
			}) {
				t.Errorf("notes = %+v, want %+v", got, tt.want)
			}

			if len(others) != 1 || others[0].line != "0 = S 2 384" {
				t.Errorf("star power = %+v, want it copied from Expert", others)
			}
		})
	}

	if again, added, _ := Reduce(out); len(added) != 0 || !bytes.Equal(again, out) {
		t.Errorf("a chart with every difficulty must come back unchanged, added %v", added)
	}

	// An open note charted at the same tick as a fretted one mustn't panic on Hard, which keeps open notes
	// and so strips the chord's frets.
	t.Run("open note in chord", func(t *testing.T) {
		chart := "[Song]\n{\n  Resolution = 192\n}\n[SyncTrack]\n{\n  0 = B 120000\n}\n[ExpertSingle]\n{\n" +
			"  0 = N 7 0\n  0 = N 2 0\n  192 = N 3 0\n  384 = N 7 0\n}\n"

		out, added, err := Reduce([]byte(chart))
		if err != nil || len(added) != 3 {
			t.Fatalf("Reduce = %v, %v; want all three lower difficulties", added, err)
		}

		p, err := parse(out)
		if err != nil {
			t.Fatal(err)
		}

		hard, _ := parseNotes(p.sections["HardSingle"])
		if len(hard) != 3 || hard[0].open || !slices.Equal(hard[0].frets, []int{2}) || !hard[2].open {
			t.Errorf("Hard = %+v, want the chord's fret, then the lone open note kept open", hard)
		}
	})
}

// Sustains end in time to let go before the next note, as Harmonix leaves them, and vanish when too
// little is left.
func TestDifficultyTrimSustains(t *testing.T) {
	chords := []chord{
		{tick: 0, sustain: 768},  // Runs into the next note: trimmed to end 1/4 beat (48) before it.
		{tick: 384, sustain: 96}, // Fits: 96 + 48 <= 192.
		{tick: 576, sustain: 96}, // Would end 24 ticks before the next note: under half a beat once trimmed.
		{tick: 696},
	}

	lowerDifficulties[0].trimSustains(chords, 192)

	for i, want := range []int{336, 96, 0, 0} {
		if chords[i].sustain != want {
			t.Errorf("sustain at %d = %d, want %d", chords[i].tick, chords[i].sustain, want)
		}
	}
}

// Lanes squeeze proportionally, as official reductions do, and between the two nearest lanes follow
// Expert's direction from the previous note.
func TestDifficultyMapLane(t *testing.T) {
	medium, easy := lowerDifficulties[1], lowerDifficulties[2]

	tests := []struct {
		name               string
		diff               difficulty
		fret, prevFret     int
		prevLane, wantLane int
	}{
		{name: "green stays green", diff: medium, fret: 0, prevFret: -1, wantLane: 0},
		{name: "orange becomes the top lane", diff: medium, fret: 4, prevFret: -1, wantLane: 3},
		{name: "blue settles on yellow", diff: medium, fret: 3, prevFret: -1, wantLane: 2},
		{name: "yellow climbing from red goes up", diff: medium, fret: 2, prevFret: 1, prevLane: 1, wantLane: 2},
		{name: "blue falling from orange goes down", diff: easy, fret: 3, prevFret: 4, prevLane: 2, wantLane: 1},
		{name: "red climbing from green goes up", diff: easy, fret: 1, prevFret: 0, prevLane: 0, wantLane: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.diff.mapLane(tt.fret, tt.prevFret, tt.prevLane); got != tt.wantLane {
				t.Errorf("mapLane = %d, want %d", got, tt.wantLane)
			}
		})
	}
}

// Chords keep their shape where they fit, but never wider than official charts allow: Hard never pairs
// green with orange and Medium spans at most three lanes.
func TestDifficultyMapChord(t *testing.T) {
	hard, medium := lowerDifficulties[0], lowerDifficulties[1]

	tests := []struct {
		name  string
		diff  difficulty
		frets []int
		want  []int
	}{
		{name: "Hard keeps a fitting chord", diff: hard, frets: []int{0, 3}, want: []int{0, 3}},
		{name: "Hard narrows green and orange", diff: hard, frets: []int{0, 4}, want: []int{1, 4}},
		{name: "Medium squeezes green and blue", diff: medium, frets: []int{0, 3}, want: []int{0, 2}},
		{name: "Medium narrows green and orange", diff: medium, frets: []int{0, 4}, want: []int{1, 3}},
		{name: "Medium spreads a squeezed chord", diff: medium, frets: []int{2, 3}, want: []int{2, 3}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.diff.mapChord(tt.frets, -1, -1); !slices.Equal(got, tt.want) {
				t.Errorf("mapChord(%v) = %v, want %v", tt.frets, got, tt.want)
			}
		})
	}
}

// Generated sections come back out byte for byte, wherever a chart editor has moved them.
func TestRemoveSections(t *testing.T) {
	out, added, err := Reduce([]byte(expertOnly))
	if err != nil {
		t.Fatal(err)
	}

	if got := RemoveSections(out, added); !bytes.Equal(got, []byte(expertOnly)) {
		t.Errorf("removing %v left\n%q\nwant the original\n%q", added, got, expertOnly)
	}

	// A chart without a trailing newline, with either line ending, comes back unchanged too.
	for _, original := range []string{strings.TrimSuffix(expertOnly, "\r\n"), strings.ReplaceAll(strings.TrimSuffix(expertOnly, "\r\n"), "\r\n", "\n")} {
		out, added, err := Reduce([]byte(original))
		if err != nil {
			t.Fatal(err)
		}

		if got := RemoveSections(out, added); !bytes.Equal(got, []byte(original)) {
			t.Errorf("removing %v left\n%q\nwant the original\n%q", added, got, original)
		}
	}

	moved := "[Song]\n{\n}\n[HardSingle]\n{\n  0 = N 0 0\n}\n[ExpertSingle]\n{\n  0 = N 0 0\n}\n"
	if got, want := string(RemoveSections([]byte(moved), []string{"HardSingle"})), "[Song]\n{\n}\n[ExpertSingle]\n{\n  0 = N 0 0\n}\n"; got != want {
		t.Errorf("RemoveSections = %q, want %q", got, want)
	}
}

func TestDifficultyReduce(t *testing.T) {
	// A Magnetic-style 16th-note sweep, resolving onto a held G, must still sweep once reduced. Keeping
	// each note's own lane samples it into noise: every other note of G R Y B R Y B O is G Y R B.
	t.Run("sweep", func(t *testing.T) {
		// sweep reduces a 16th-note G R Y B R Y B O sweep at bpm, leaving out the held G that ends it.
		sweep := func(diff difficulty, bpm int) string {
			var chart strings.Builder

			fmt.Fprintf(&chart, "[Song]\n{\n  Resolution = 192\n}\n[SyncTrack]\n{\n  0 = B %d\n}\n[ExpertSingle]\n{\n", bpm*1000)

			for i, lane := range strings.Repeat("GRYBRYBO", 4) {
				fmt.Fprintf(&chart, "  %d = N %d 0\n", i*48, strings.IndexRune("GRYBO", lane))
			}

			chart.WriteString("  1536 = N 0 192\n}\n")

			p, err := parse([]byte(chart.String()))
			if err != nil {
				t.Fatal(err)
			}

			expert, _ := parseNotes(p.sections["ExpertSingle"])
			reduced := diff.reduce(expert, p)

			var b strings.Builder
			for _, c := range reduced[:len(reduced)-1] {
				b.WriteByte("GRYBO"[c.frets[0]])
			}

			return b.String()
		}

		// Each difficulty thins the sweep, Hard to 8ths and Medium and Easy further, so instead of sampling
		// it the line steps a lane per note up to the difficulty's top lane and back.
		for _, diff := range lowerDifficulties {
			got := sweep(diff, 150)
			for i := 1; i < len(got); i++ {
				if d := strings.IndexByte("GRYBO", got[i]) - strings.IndexByte("GRYBO", got[i-1]); d != 1 && d != -1 {
					t.Errorf("%s = %s, want it to move one lane per note", diff.name, got)

					break
				}
			}

			if !strings.ContainsRune(got, rune("GRYBO"[diff.lanes-1])) {
				t.Errorf("%s = %s, want the sweep to reach its top lane", diff.name, got)
			}
		}

		// A sweep kept whole stays as charted: at 60 BPM Hard keeps every 16th.
		if got := sweep(lowerDifficulties[0], 60); got != strings.Repeat("GRYBRYBO", 4) {
			t.Errorf("Hard at 60 BPM = %s, want the sweep unchanged", got)
		}
	})

	// A run's last note survives thinning even on a weak 16th, or the phrase ends a note early.
	t.Run("run end", func(t *testing.T) {
		p, err := parse([]byte("[Song]\n{\n  Resolution = 192\n}\n[SyncTrack]\n{\n  0 = B 150000\n}\n" +
			"[ExpertSingle]\n{\n  0 = N 0 0\n  48 = N 1 0\n  96 = N 2 0\n  144 = N 3 0\n  384 = N 0 0\n}\n"))
		if err != nil {
			t.Fatal(err)
		}

		expert, _ := parseNotes(p.sections["ExpertSingle"])

		var ticks []int
		for _, c := range lowerDifficulties[0].reduce(expert, p) {
			ticks = append(ticks, c.tick)
		}

		// 16ths at 150 BPM come in bursts of two on Hard: the run keeps its downbeat, 8th and last note.
		if want := []int{0, 96, 144, 384}; !slices.Equal(ticks, want) {
			t.Errorf("Hard ticks = %v, want %v", ticks, want)
		}
	})
}

func TestParseNotes(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []chord
	}{
		{name: "fretted and open notes", lines: []string{"0 = N 0 0", "0 = N 2 96", "192 = N 7 0"}, want: []chord{{tick: 0, frets: []int{0, 2}, sustain: 96}, {tick: 192, open: true}}},
		{name: "negative fret is not a lane", lines: []string{"0 = N -1 0", "192 = N 1 0"}, want: []chord{{tick: 192, frets: []int{1}}}},
		{name: "fret beyond the lanes is ignored", lines: []string{"0 = N 5 0", "192 = N 1 0"}, want: []chord{{tick: 192, frets: []int{1}}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := parseNotes(tt.lines)
			if !slices.EqualFunc(got, tt.want, func(a chord, b chord) bool {
				return a.tick == b.tick && slices.Equal(a.frets, b.frets) && a.sustain == b.sustain && a.open == b.open
			}) {
				t.Errorf("parseNotes() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
