package notes

import (
	"maps"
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

func TestChartSequences(t *testing.T) {
	tests := []struct {
		content string
		name    string
		want    map[string][]string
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
			sequences, err := chartSequences([]byte(tt.content))
			if err != nil {
				t.Fatalf("chartSequences failed: %v", err)
			}

			got := make(map[string][]string, len(sequences))
			for inst, diffs := range sequences {
				got[inst] = slices.Sorted(maps.Keys(diffs))
			}

			if !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("chartSequences difficulties = %v, want %v", got, tt.want)
			}

			if single := sequences["Single"]; tt.content == fullChart && (single["Expert"] != single["Hard"] || single["Hard"] == single["Medium"]) {
				t.Errorf("identical sections should compare equal and different ones unequal: %q", single)
			}
		})
	}
}
