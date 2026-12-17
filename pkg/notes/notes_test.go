package notes

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// writeChart writes content as a notes.chart and returns its path.
func writeChart(t *testing.T, content string) string {
	t.Helper()

	chartPath := filepath.Join(t.TempDir(), "notes.chart")
	if err := os.WriteFile(chartPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write chart file: %v", err)
	}

	return chartPath
}

// writeMIDI writes data as a notes.mid and returns its path.
func writeMIDI(t *testing.T, data []byte) string {
	t.Helper()

	midiPath := filepath.Join(t.TempDir(), "notes.mid")
	if err := os.WriteFile(midiPath, data, 0o644); err != nil {
		t.Fatalf("write midi file: %v", err)
	}

	return midiPath
}

func TestReduce(t *testing.T) {
	tests := []struct {
		data []byte
		name string
		want []string
	}{
		{name: "chart", data: []byte(expertOnly), want: []string{"HardSingle", "EasySingle"}},
		{name: "midi", data: midiAt120(expertGuitar), want: []string{"HardSingle", "MediumSingle", "EasySingle"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, added, err := Reduce(tt.data); err != nil || !slices.Equal(added, tt.want) {
				t.Errorf("Reduce = %v, %v, want %v", added, err, tt.want)
			}
		})
	}
}

func TestRemoveSections(t *testing.T) {
	tests := []struct {
		data []byte
		name string
	}{
		{name: "chart", data: []byte(expertOnly)},
		{name: "midi", data: midiAt120(expertGuitar)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			generated, added, err := Reduce(tt.data)
			if err != nil {
				t.Fatal(err)
			}

			if got, err := RemoveSections(generated, added); err != nil || !bytes.Equal(got, tt.data) {
				t.Errorf("RemoveSections(%v) = %v, want the original %.4q back", added, err, tt.data)
			}
		})
	}
}

func TestSectionParts(t *testing.T) {
	tests := []struct {
		diff    string
		inst    string
		name    string
		ok      bool
		section string
	}{
		{name: "guitar", section: "HardSingle", diff: "Hard", inst: "Single", ok: true},
		{name: "two-word instrument", section: "EasyDoubleBass", diff: "Easy", inst: "DoubleBass", ok: true},
		{name: "keyboard", section: "ExpertKeyboard", diff: "Expert", inst: "Keyboard", ok: true},
		{name: "not a part", section: "Events"},
		{name: "unknown instrument", section: "HardBanjo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diff, inst, ok := SectionParts(tt.section)
			if diff != tt.diff || inst != tt.inst || ok != tt.ok {
				t.Errorf("SectionParts(%q) = %q, %q, %v, want %q, %q, %v", tt.section, diff, inst, ok, tt.diff, tt.inst, tt.ok)
			}
		})
	}
}

func TestSequences(t *testing.T) {
	tests := []struct {
		name string
		path func(t *testing.T) string
		want map[string][]string
	}{
		{name: "chart", path: func(t *testing.T) string { return writeChart(t, fullChart) }, want: map[string][]string{"Single": {"Easy", "Expert", "Hard", "Medium"}}},
		{name: "midi", path: func(t *testing.T) string { return writeMIDI(t, midiAt120(expertGuitar)) }, want: map[string][]string{"Single": {"Expert"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sequences, err := Sequences(tt.path(t))
			if err != nil {
				t.Fatal(err)
			}

			got := make(map[string][]string, len(sequences))
			for inst, diffs := range sequences {
				got[inst] = slices.Sorted(maps.Keys(diffs))
			}

			if !maps.EqualFunc(got, tt.want, slices.Equal) {
				t.Errorf("Sequences difficulties = %v, want %v", got, tt.want)
			}
		})
	}

	// The scan tells a read failure from a malformed chart by its *fs.PathError.
	t.Run("missing file", func(t *testing.T) {
		if _, err := Sequences(filepath.Join(t.TempDir(), "missing.chart")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Sequences(missing.chart) = %v, want fs.ErrNotExist", err)
		}
	})
}
