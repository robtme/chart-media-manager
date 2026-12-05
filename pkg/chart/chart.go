// Package chart reads which instruments and difficulties a notes.chart charts.
package chart

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// maxLineSize allows .chart lines far past bufio.Scanner's 64 KB default; a long event line would
// otherwise fail the parse and get the song archived as having no valid difficulty.
const maxLineSize = 1 << 20

var (
	// Difficulties lists a chart's difficulties, easiest first.
	Difficulties = []string{"Easy", "Medium", "Hard", "Expert"}
	instruments  = []string{
		"Single",
		"DoubleGuitar",
		"Bass",
		"DoubleBass",
		"Rhythm",
		"DoubleRhythm",
		"Drums",
		"Keyboard",
		"GHLGuitar",
		"GHLBass",
		"GHLCoop",
		"GHLRhythm",
	}
)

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

// Sequences returns each instrument's charted difficulties mapped to their note (N) event lines. Other
// events (star power, solos) are left out, so a section holding only those counts as uncharted.
func Sequences(path string) (map[string]map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("open chart: %w", err)
	}

	parsed, err := parse(data)
	if err != nil {
		return nil, err
	}

	sequences := make(map[string]map[string]string)

	for section, lines := range parsed.sections {
		diff, inst, ok := SectionParts(section)
		if !ok {
			continue
		}

		var b strings.Builder

		for _, line := range lines {
			if strings.Contains(line, "= N ") {
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}

		if b.Len() == 0 {
			continue
		}

		if sequences[inst] == nil {
			sequences[inst] = make(map[string]string)
		}

		sequences[inst][diff] = b.String()
	}

	return sequences, nil
}

// newScanner reads r line by line with room for maxLineSize.
func newScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxLineSize)

	return scanner
}
