package notes

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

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
		diff     difficulty
		fret     int
		name     string
		prevFret int
		prevLane int
		wantLane int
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
				t.Errorf("mapLane(%d, %d, %d) = %d, want %d", tt.fret, tt.prevFret, tt.prevLane, got, tt.wantLane)
			}
		})
	}
}

// Chords keep their shape where they fit, but never wider than official charts allow: Hard never pairs
// green with orange and Medium spans at most three lanes.
func TestDifficultyMapChord(t *testing.T) {
	hard, medium := lowerDifficulties[0], lowerDifficulties[1]

	tests := []struct {
		diff  difficulty
		frets []int
		name  string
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

func TestDifficultyReduce(t *testing.T) {
	// A Magnetic-style 16th-note sweep, resolving onto a held G, must still sweep once reduced. Keeping
	// each note's own lane samples it into noise: every other note of G R Y B R Y B O is G Y R B.
	t.Run("sweep", func(t *testing.T) {
		// sweep reduces a 16th-note G R Y B R Y B O sweep at bpm, leaving out the held G that ends it.
		sweep := func(t *testing.T, diff difficulty, bpm int) string {
			t.Helper()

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
			reduced := diff.reduce(expert, &p.timing)

			var b strings.Builder
			for _, c := range reduced[:len(reduced)-1] {
				b.WriteByte("GRYBO"[c.frets[0]])
			}

			return b.String()
		}

		// Each difficulty thins the sweep, Hard to 8ths and Medium and Easy further, so instead of sampling
		// it the line steps a lane per note up to the difficulty's top lane and back.
		for _, diff := range lowerDifficulties {
			t.Run(diff.name, func(t *testing.T) {
				got := sweep(t, diff, 150)
				for i := 1; i < len(got); i++ {
					if d := strings.IndexByte("GRYBO", got[i]) - strings.IndexByte("GRYBO", got[i-1]); d != 1 && d != -1 {
						t.Errorf("%s = %s, want it to move one lane per note", diff.name, got)

						break
					}
				}

				if !strings.ContainsRune(got, rune("GRYBO"[diff.lanes-1])) {
					t.Errorf("%s = %s, want the sweep to reach its top lane", diff.name, got)
				}
			})
		}

		// A sweep kept whole stays as charted: at 60 BPM Hard keeps every 16th.
		if got := sweep(t, lowerDifficulties[0], 60); got != strings.Repeat("GRYBRYBO", 4) {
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
		for _, c := range lowerDifficulties[0].reduce(expert, &p.timing) {
			ticks = append(ticks, c.tick)
		}

		// 16ths at 150 BPM come in bursts of two on Hard: the run keeps its downbeat, 8th and last note.
		if want := []int{0, 96, 144, 384}; !slices.Equal(ticks, want) {
			t.Errorf("Hard ticks = %v, want %v", ticks, want)
		}
	})
}
