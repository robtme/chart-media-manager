package notes

import (
	"bytes"
	"errors"
	"fmt"
)

const (
	microsInSec = 1e6
	// shortNoteDivisor sets an unsustained gem's length, a fraction of a beat: a MIDI note needs one, far
	// below any sustain cutoff.
	shortNoteDivisor = 32
)

// errInexactMIDI marks an instrument whose added gems couldn't be removed to restore its track exactly, as
// removal and the chart hash shares compare depend on; reduceMIDI skips it.
var errInexactMIDI = errors.New("generated notes couldn't be removed exactly")

// reduceMIDI is Reduce for a notes.mid: it adds the Hard, Medium and Easy gems a 5-fret instrument's track
// lacks, returning the file and the generated difficulties named as .chart sections. A difficulty with any
// gems is never touched, and removeMIDISections restores the file byte for byte.
func reduceMIDI(data []byte) ([]byte, []string, error) {
	file, err := parseMIDI(data)
	if err != nil {
		return nil, nil, fmt.Errorf("parse midi: %w", err)
	}

	tm := &timing{resolution: file.resolution, tempos: midiTempoMap(file.tempos, file.resolution)}

	var added []string

	for _, inst := range instruments {
		if !Reducible(inst) {
			continue
		}

		gems := file.gems(inst)

		chords := gemChords(gems[difficultyExpert])
		if len(chords) == 0 {
			continue
		}

		lower := make(map[string][]gem)

		var difficulties []string

		for _, diff := range lowerDifficulties {
			if len(gems[diff.name]) == 0 {
				lower[diff.name] = chordGems(diff.reduce(chords, tm), tm.resolution)
				difficulties = append(difficulties, diff.name)
			}
		}

		if len(difficulties) == 0 {
			continue
		}

		err = addRemovable(file, inst, lower, difficulties)
		if errors.Is(err, errInexactMIDI) {
			continue
		}

		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", inst, err)
		}

		for _, diff := range difficulties {
			added = append(added, diff+inst)
		}
	}

	if len(added) == 0 {
		return data, nil, nil
	}

	return file.data, added, nil
}

// removeMIDISections removes the named difficulties, as .chart sections, from a notes.mid.
func removeMIDISections(data []byte, names []string) ([]byte, error) {
	byInst := make(map[string][]string)

	for _, name := range names {
		if diff, inst, ok := SectionParts(name); ok {
			byInst[inst] = append(byInst[inst], diff)
		}
	}

	if len(byInst) == 0 {
		return data, nil
	}

	file, err := parseMIDI(data)
	if err != nil {
		return nil, fmt.Errorf("parse midi: %w", err)
	}

	for inst, diffs := range byInst {
		if err = file.removeGems(inst, diffs); err != nil {
			return nil, fmt.Errorf("%s: remove gems: %w", inst, err)
		}
	}

	return file.data, nil
}

// addRemovable adds an instrument's gems, leaving the file as it was when removeGems couldn't take them back
// out exactly.
func addRemovable(file *midiFile, inst string, gems map[string][]gem, difficulties []string) error {
	// addGems swaps in a fresh parse and never mutates the old one, so a copy restores it.
	before := *file

	if err := file.addGems(inst, gems); err != nil {
		return fmt.Errorf("add gems: %w", err)
	}

	check, err := parseMIDI(file.data)
	if err != nil {
		return fmt.Errorf("parse midi: %w", err)
	}

	if err = check.removeGems(inst, difficulties); err != nil {
		return fmt.Errorf("remove gems: %w", err)
	}

	if !bytes.Equal(check.data, before.data) {
		*file = before

		return errInexactMIDI
	}

	return nil
}

// chordGems turns reduced chords into gems.
func chordGems(chords []chord, resolution int) []gem {
	var gems []gem

	for _, c := range chords {
		length := c.sustain
		if length <= 0 {
			length = max(1, resolution/shortNoteDivisor)
		}

		if c.open {
			gems = append(gems, gem{length: length, open: true, tick: c.tick})
		}

		for _, f := range c.frets {
			gems = append(gems, gem{fret: f, length: length, tick: c.tick})
		}
	}

	return gems
}

// gemChords groups gems into chords by tick, as parseNotes does a section's notes.
func gemChords(gems []gem) []chord {
	var chords []chord

	byTick := make(map[int]int)

	for _, g := range gems {
		i, ok := byTick[g.tick]
		if !ok {
			i = len(chords)
			byTick[g.tick] = i
			chords = append(chords, chord{tick: g.tick})
		}

		c := &chords[i]
		c.sustain = max(c.sustain, g.length)

		if g.open {
			c.open = true
		} else {
			c.frets = append(c.frets, g.fret)
		}
	}

	return sortChords(chords)
}

// midiTempoMap turns MIDI tempo changes into segments for converting ticks to seconds.
func midiTempoMap(changes []midiTempo, resolution int) []tempo {
	tempos := []tempo{{secsPerTick: secondsInMin / (defaultBPM * float64(resolution))}}

	for _, c := range changes {
		if c.microsPerBeat <= 0 {
			continue
		}

		tempos = appendTempo(tempos, c.tick, float64(c.microsPerBeat)/microsInSec/float64(resolution))
	}

	return tempos
}
