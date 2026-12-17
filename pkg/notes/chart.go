package notes

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// maxLineSize allows .chart lines far past bufio.Scanner's 64 KB default; a long event line would
// otherwise fail the parse and get the song archived as having no valid difficulty.
const maxLineSize = 1 << 20

// chartSequences is Sequences for a notes.chart: each difficulty maps to its note (N) event lines. Other
// events (star power, solos) are left out, so a section holding only those counts as uncharted.
func chartSequences(data []byte) (map[string]map[string]string, error) {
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

// parse splits a chart into sections, pulling out its resolution and tempo changes.
func parse(data []byte) (*parsedChart, error) {
	parsed := &parsedChart{sections: make(map[string][]string), resolution: defaultResolution}
	scanner := newScanner(bytes.NewReader(data))

	var bpms []event
	var section string

	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			if _, ok := parsed.sections[section]; !ok {
				parsed.sections[section] = nil
			}

			continue
		}

		if line == "{" || line == "}" || line == "" {
			continue
		}

		fields := strings.Fields(line)

		switch {
		case section == "Song" && len(fields) >= 3 && fields[0] == "Resolution":
			if res, err := strconv.Atoi(fields[2]); err == nil && res > 0 {
				parsed.resolution = res
			}
		case section == "SyncTrack" && len(fields) >= 4 && fields[2] == "B":
			if tick, err := strconv.Atoi(fields[0]); err == nil {
				bpms = append(bpms, event{tick: tick, line: fields[3]})
			}
		default:
			parsed.sections[section] = append(parsed.sections[section], line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read chart: %w", err)
	}

	parsed.tempos = tempoMap(bpms, parsed.resolution)

	return parsed, nil
}

// parsedChart is a chart split into its sections, with the tempo map to time them.
type parsedChart struct {
	timing

	sections map[string][]string
}

// tempoMap turns B events into segments for converting ticks to seconds.
func tempoMap(bpms []event, resolution int) []tempo {
	slices.SortStableFunc(bpms, func(a event, b event) int { return cmp.Compare(a.tick, b.tick) })

	tempos := []tempo{{secsPerTick: secondsInMin / (defaultBPM * float64(resolution))}}

	for _, b := range bpms {
		milliBPM, err := strconv.Atoi(b.line)
		if err != nil || milliBPM <= 0 {
			continue
		}

		tempos = appendTempo(tempos, b.tick, secondsInMin*bpmScale/(float64(milliBPM)*float64(resolution)))
	}

	return tempos
}
