package notes

import (
	"bytes"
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

func TestReduceChart(t *testing.T) {
	out, added, err := reduceChart([]byte(expertOnly))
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

	if again, added, _ := reduceChart(out); len(added) != 0 || !bytes.Equal(again, out) {
		t.Errorf("a chart with every difficulty must come back unchanged, added %v", added)
	}

	// An open note charted at the same tick as a fretted one mustn't panic on Hard, which keeps open notes
	// and so strips the chord's frets.
	t.Run("open note in chord", func(t *testing.T) {
		chart := "[Song]\n{\n  Resolution = 192\n}\n[SyncTrack]\n{\n  0 = B 120000\n}\n[ExpertSingle]\n{\n" +
			"  0 = N 7 0\n  0 = N 2 0\n  192 = N 3 0\n  384 = N 7 0\n}\n"

		out, added, err := reduceChart([]byte(chart))
		if err != nil || len(added) != 3 {
			t.Fatalf("reduceChart = %v, %v, want all three lower difficulties", added, err)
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

// Generated sections come back out byte for byte, wherever a chart editor has moved them.
func TestRemoveChartSections(t *testing.T) {
	// A chart without a trailing newline, with either line ending, comes back unchanged too.
	tests := []struct {
		name     string
		original string
	}{
		{name: "trailing newline", original: expertOnly},
		{name: "no trailing newline", original: strings.TrimSuffix(expertOnly, "\r\n")},
		{name: "no trailing newline with LF endings", original: strings.ReplaceAll(strings.TrimSuffix(expertOnly, "\r\n"), "\r\n", "\n")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, added, err := reduceChart([]byte(tt.original))
			if err != nil {
				t.Fatal(err)
			}

			if got := removeChartSections(out, added); !bytes.Equal(got, []byte(tt.original)) {
				t.Errorf("removing %v left\n%q\nwant the original\n%q", added, got, tt.original)
			}
		})
	}

	t.Run("moved section", func(t *testing.T) {
		moved := "[Song]\n{\n}\n[HardSingle]\n{\n  0 = N 0 0\n}\n[ExpertSingle]\n{\n  0 = N 0 0\n}\n"
		if got, want := string(removeChartSections([]byte(moved), []string{"HardSingle"})), "[Song]\n{\n}\n[ExpertSingle]\n{\n  0 = N 0 0\n}\n"; got != want {
			t.Errorf("removeChartSections = %q, want %q", got, want)
		}
	})
}

func TestParseNotes(t *testing.T) {
	tests := []struct {
		lines []string
		name  string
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
				t.Errorf("parseNotes(%q) = %+v, want %+v", tt.lines, got, tt.want)
			}
		})
	}
}
