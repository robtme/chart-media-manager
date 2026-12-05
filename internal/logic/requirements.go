package logic

import (
	"fmt"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// instrumentPrettyNames maps source instrument names (see model.SourceInstrumentName) to display names.
var instrumentPrettyNames = map[string]string{
	"bass":          "Bass",
	"bassghl":       "GHL Bass",
	"drums":         "Drums",
	"guitar":        "Guitar",
	"guitarcoop":    "Co-op Guitar",
	"guitarcoopghl": "GHL Co-op",
	"guitarghl":     "GHL Guitar",
	"keys":          "Keys",
	"rhythm":        "Rhythm",
	"rhythmghl":     "GHL Rhythm",
	"vocals":        "Vocals",
}

// instrumentDifficulties finds a required instrument in a song's instruments, exactly, then by
// model.SameInstrument.
func instrumentDifficulties(instruments map[string][]string, instrument string) ([]string, bool) {
	if diffs, ok := instruments[instrument]; ok {
		return diffs, true
	}

	for name, diffs := range instruments {
		if model.SameInstrument(name, instrument) {
			return diffs, true
		}
	}

	return nil, false
}

// meetsRequirements reports whether a library song has every required instrument at its difficulty.
func meetsRequirements(song *model.Song, reqs []model.InstrumentRequirement) (bool, string) {
	unmet := unmetRequirements(song.Instruments, reqs)
	if len(unmet) == 0 {
		return true, ""
	}

	req := unmet[0]
	if _, ok := instrumentDifficulties(song.Instruments, req.Instrument); !ok {
		return false, "missing instrument: " + prettyInstrumentName(req.Instrument)
	}

	return false, fmt.Sprintf("missing difficulty %s for %s", req.MinDifficulty, prettyInstrumentName(req.Instrument))
}

// prettyInstrumentName returns an instrument's display name.
func prettyInstrumentName(name string) string {
	if pretty, ok := instrumentPrettyNames[model.SourceInstrumentName(name)]; ok {
		return pretty
	}

	return name
}

// unmetRequirements returns the requirements instruments don't chart, in order; library songs and search
// results are judged by this one rule.
func unmetRequirements(instruments map[string][]string, reqs []model.InstrumentRequirement) []model.InstrumentRequirement {
	var unmet []model.InstrumentRequirement

	for _, req := range reqs {
		if diffs, ok := instrumentDifficulties(instruments, req.Instrument); !ok || !model.HasDifficulty(diffs, req.MinDifficulty) {
			unmet = append(unmet, req)
		}
	}

	return unmet
}
