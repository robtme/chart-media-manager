package notes

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// fretTap and fretOpen are the .chart note frets beyond the five lanes.
const (
	fretOpen = 7
	fretTap  = 6
)

// reduceChart is Reduce for a notes.chart: it generates the Hard, Medium and Easy sections a 5-fret
// instrument lacks from its Expert notes. It returns data with the new sections appended, leaving every
// original byte in place, and their names. Sections that exist, even without notes, are never touched.
func reduceChart(data []byte) ([]byte, []string, error) {
	parsed, err := parse(data)
	if err != nil {
		return nil, nil, err
	}

	newline := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		newline = "\r\n"
	}

	var added []string
	var out strings.Builder

	for _, inst := range instruments {
		if !Reducible(inst) {
			continue
		}

		chords, others := parseNotes(parsed.sections[difficultyExpert+inst])
		if len(chords) == 0 {
			continue
		}

		for _, diff := range lowerDifficulties {
			name := diff.name + inst
			if _, exists := parsed.sections[name]; exists {
				continue
			}

			writeSection(&out, name, diff.reduce(chords, &parsed.timing), others, newline)

			added = append(added, name)
		}
	}

	if len(added) == 0 {
		return data, nil, nil
	}

	// A chart without a trailing newline keeps that shape, so RemoveSections can restore it byte for byte.
	result := slices.Clip(data)
	sections := out.String()

	if len(result) > 0 && result[len(result)-1] != '\n' {
		result = append(result, newline...)
		sections = strings.TrimSuffix(sections, newline)
	}

	return append(result, sections...), added, nil
}

// removeChartSections returns data without the named sections, header through closing brace, leaving every
// other byte in place: what reduceChart appended can be taken back out.
func removeChartSections(data []byte, names []string) []byte {
	out := make([]byte, 0, len(data))
	skipping := false
	unterminated := len(data) > 0 && data[len(data)-1] != '\n'

	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n') + 1
		if end == 0 {
			end = len(data)
		}

		line := data[:end]
		data = data[end:]
		trimmed := strings.TrimSpace(strings.TrimPrefix(string(line), "\ufeff"))

		switch {
		case skipping:
			skipping = trimmed != "}"
		case strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") && slices.Contains(names, trimmed[1:len(trimmed)-1]):
			skipping = true
		default:
			out = append(out, line...)
		}
	}

	// Reduce separated its sections from an unterminated chart with a newline; that goes with them.
	if unterminated {
		out = bytes.TrimSuffix(out, []byte("\n"))
		out = bytes.TrimSuffix(out, []byte("\r"))
	}

	return out
}

// event is any other line in a section, such as star power or a solo marker.
type event struct {
	line string
	tick int
}

// parseNotes groups a section's note events into chords by tick, keeping its other events as lines.
// Forced flags are dropped: removing notes changes which notes are natural HOPOs, so a flip would
// land on the wrong ones.
func parseNotes(lines []string) ([]chord, []event) {
	var chords []chord
	var others []event

	byTick := make(map[int]int)

	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[1] != "=" {
			continue
		}

		tick, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}

		if fields[2] != "N" {
			others = append(others, event{tick: tick, line: line})

			continue
		}

		if len(fields) < noteFields {
			continue
		}

		fret, err1 := strconv.Atoi(fields[3])
		sustain, err2 := strconv.Atoi(fields[4])

		if err1 != nil || err2 != nil {
			continue
		}

		i, ok := byTick[tick]
		if !ok {
			i = len(chords)
			byTick[tick] = i
			chords = append(chords, chord{tick: tick})
		}

		c := &chords[i]

		switch {
		case fret >= 0 && fret < lanesFull:
			c.frets = append(c.frets, fret)
		case fret == fretOpen:
			c.open = true
		case fret == fretTap:
			c.tap = true
		default:
			continue
		}

		c.sustain = max(c.sustain, sustain)
	}

	chords = slices.DeleteFunc(chords, func(c chord) bool { return len(c.frets) == 0 && !c.open })

	return sortChords(chords), others
}

// writeSection appends a section made of chords and the other events, in tick order.
func writeSection(out *strings.Builder, name string, chords []chord, others []event, newline string) {
	lines := make([]event, 0, len(chords)+len(others))

	for _, c := range chords {
		if c.open {
			lines = append(lines, event{tick: c.tick, line: fmt.Sprintf("%d = N %d %d", c.tick, fretOpen, c.sustain)})
		}

		for _, f := range c.frets {
			lines = append(lines, event{tick: c.tick, line: fmt.Sprintf("%d = N %d %d", c.tick, f, c.sustain)})
		}

		if c.tap {
			lines = append(lines, event{tick: c.tick, line: fmt.Sprintf("%d = N %d 0", c.tick, fretTap)})
		}
	}

	lines = append(lines, others...)
	slices.SortStableFunc(lines, func(a event, b event) int { return cmp.Compare(a.tick, b.tick) })

	out.WriteString("[" + name + "]" + newline + "{" + newline)

	for _, e := range lines {
		out.WriteString("  " + e.line + newline)
	}

	out.WriteString("}" + newline)
}
