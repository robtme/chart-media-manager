// Package notes reads a song's notes file, a notes.chart or a notes.mid, and generates or removes its lower
// difficulties. Each function works out the format from the data, so callers never branch on it.
package notes

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
)

// The difficulty and instrument names both formats are read into.
const (
	difficultyEasy   = "Easy"
	difficultyExpert = "Expert"
	difficultyHard   = "Hard"
	difficultyMedium = "Medium"
	instrumentDrums  = "Drums"
	instrumentSingle = "Single"
)

var (
	// Difficulties lists a chart's difficulties, easiest first; a Phase Shift sysex names one by its index.
	Difficulties = []string{difficultyEasy, difficultyMedium, difficultyHard, difficultyExpert}

	instruments = []string{
		instrumentSingle,
		"DoubleGuitar",
		"Bass",
		"DoubleBass",
		"Rhythm",
		"DoubleRhythm",
		instrumentDrums,
		"Keyboard",
		"GHLGuitar",
		"GHLBass",
		"GHLCoop",
		"GHLRhythm",
	}
)

// Reduce generates the Hard, Medium and Easy parts a notes file's 5-fret instruments lack from their Expert
// notes, returning the file and the parts generated, named as .chart sections ("HardSingle"). A part that
// exists is never touched, and RemoveSections restores the file byte for byte.
func Reduce(data []byte) ([]byte, []string, error) {
	if isMIDI(data) {
		return reduceMIDI(data)
	}

	return reduceChart(data)
}

// Reducible reports whether Reduce generates difficulties for an instrument: 5-fret parts only.
func Reducible(inst string) bool {
	return inst != instrumentDrums && !strings.HasPrefix(inst, "GHL")
}

// RemoveSections returns a notes file without the named parts, as .chart section names.
func RemoveSections(data []byte, names []string) ([]byte, error) {
	if isMIDI(data) {
		return removeMIDISections(data, names)
	}

	return removeChartSections(data, names), nil
}

// SectionParts splits a difficulty section name such as "HardSingle" into its difficulty and instrument,
// the names Sequences keys its results by, reporting false for any other section.
func SectionParts(section string) (string, string, bool) {
	for _, diff := range Difficulties {
		if inst, found := strings.CutPrefix(section, diff); found && slices.Contains(instruments, inst) {
			return diff, inst, true
		}
	}

	return "", "", false
}

// Sequences returns each instrument's charted difficulties mapped to a string of their notes, equal for two
// difficulties exactly when they chart the same notes.
func Sequences(path string) (map[string]map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read notes: %w", err)
	}

	if isMIDI(data) {
		return midiSequences(data)
	}

	return chartSequences(data)
}

// isMIDI reports whether data is a Standard MIDI File rather than .chart text.
func isMIDI(data []byte) bool {
	return bytes.HasPrefix(data, []byte(midiHeaderID))
}
