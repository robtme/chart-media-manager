package chart

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const fullChart = `[Song]
{
  Name = "Test Song"
  Artist = "Test Artist"
}
[SyncTrack]
{
  0 = TS 4
  0 = B 120000
}
[ExpertSingle]
{
  0 = N 0 0
  100 = N 1 0
}
[HardSingle]
{
  0 = N 0 0
  100 = N 1 0
}
[MediumSingle]
{
  0 = N 0 0
}
[EasySingle]
{
  0 = N 0 0
}
`

func writeChart(t *testing.T, content string) string {
	t.Helper()

	chartPath := filepath.Join(t.TempDir(), "notes.chart")
	if err := os.WriteFile(chartPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write chart file: %v", err)
	}

	return chartPath
}

func TestSequences(t *testing.T) {
	tests := []struct {
		want    map[string][]string
		name    string
		content string
	}{
		{name: "every difficulty charted", content: fullChart, want: map[string][]string{"Single": {"Easy", "Expert", "Hard", "Medium"}}},
		{
			// Sections holding only star power are uncharted, so they can't count as identical either.
			name: "star power only sections",
			content: `[ExpertSingle]
{
  0 = N 0 0
}
[HardSingle]
{
  17280 = S 2 3720
}
[EasyDrums]
{
  0 = S 2 100
}
[MediumDrums]
{
  0 = S 2 100
}
[HardDrums]
{
  0 = S 2 100
}
`,
			want: map[string][]string{"Single": {"Expert"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sequences, err := Sequences(writeChart(t, tt.content))
			if err != nil {
				t.Fatalf("Sequences failed: %v", err)
			}

			got := make(map[string][]string, len(sequences))
			for inst, diffs := range sequences {
				got[inst] = slices.Sorted(maps.Keys(diffs))
			}

			if !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("Sequences difficulties = %v, want %v", got, tt.want)
			}

			if single := sequences["Single"]; tt.content == fullChart && (single["Expert"] != single["Hard"] || single["Hard"] == single["Medium"]) {
				t.Errorf("identical sections should compare equal and different ones unequal: %q", single)
			}
		})
	}
}

func TestSectionParts(t *testing.T) {
	tests := []struct {
		section, diff, inst string
		ok                  bool
	}{
		{section: "HardSingle", diff: "Hard", inst: "Single", ok: true},
		{section: "EasyDoubleBass", diff: "Easy", inst: "DoubleBass", ok: true},
		{section: "ExpertKeyboard", diff: "Expert", inst: "Keyboard", ok: true},
		{section: "Events"},
		{section: "HardBanjo"},
	}

	for _, tt := range tests {
		diff, inst, ok := SectionParts(tt.section)
		if diff != tt.diff || inst != tt.inst || ok != tt.ok {
			t.Errorf("SectionParts(%q) = %q, %q, %v, want %q, %q, %v", tt.section, diff, inst, ok, tt.diff, tt.inst, tt.ok)
		}
	}
}
