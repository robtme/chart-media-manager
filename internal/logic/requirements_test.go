package logic

import (
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestMeetsRequirements(t *testing.T) {
	song := &model.Song{
		Instruments: map[string][]string{
			"Single": {"Expert", "Hard"},
			"Bass":   {"Expert"},
		},
	}

	tests := []struct {
		name     string
		reqs     []model.InstrumentRequirement
		expected bool
		reason   string
	}{
		{
			name:     "No requirements",
			reqs:     nil,
			expected: true,
			reason:   "",
		},
		{
			name: "Meets requirements",
			reqs: []model.InstrumentRequirement{
				{Instrument: "Single", MinDifficulty: "Hard"},
			},
			expected: true,
			reason:   "",
		},
		{
			name: "Missing instrument",
			reqs: []model.InstrumentRequirement{
				{Instrument: "Drums", MinDifficulty: "Expert"},
			},
			expected: false,
			reason:   "missing instrument: Drums",
		},
		{
			name: "Missing difficulty",
			reqs: []model.InstrumentRequirement{
				{Instrument: "Bass", MinDifficulty: "Hard"},
			},
			expected: false,
			reason:   "missing difficulty Hard for Bass",
		},
		{
			name: "Missing instrument (pretty name)",
			reqs: []model.InstrumentRequirement{
				{Instrument: "Keyboard", MinDifficulty: "Expert"},
			},
			expected: false,
			reason:   "missing instrument: Keys",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			met, reason := meetsRequirements(song, tt.reqs)
			if met != tt.expected {
				t.Errorf("expected met %v, got %v", tt.expected, met)
			}

			if reason != tt.reason {
				t.Errorf("expected reason %q, got %q", tt.reason, reason)
			}
		})
	}
}

func TestPrettyInstrumentName(t *testing.T) {
	tests := map[string]string{
		"Single":       "Guitar",
		"guitar":       "Guitar",
		"doubleguitar": "Co-op Guitar",
		"guitarghl":    "GHL Guitar",
		"GHLGuitar":    "GHL Guitar",
		"DoubleBass":   "Bass",
		"Keyboard":     "Keys",
		"Mystery":      "Mystery",
	}

	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			if got := prettyInstrumentName(name); got != want {
				t.Errorf("prettyInstrumentName(%q) = %q, want %q", name, got, want)
			}
		})
	}
}
