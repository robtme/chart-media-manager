package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/chart-media-manager/pkg/notes"
	"gopkg.in/ini.v1"
)

// generatedKey is the song.ini key listing the chart sections CMM generated (comma-separated), so they
// can be removed or regenerated without touching hand-charted ones. Games ignore keys they don't know.
const generatedKey = "cmm_generated"

// generatedSections parses a song section's generatedKey. Only sections Reduce could have made are kept:
// the key arrives with downloaded songs, and removal deletes whatever it names.
func generatedSections(section *ini.Section) []string {
	var sections []string

	for name := range strings.SplitSeq(iniValue(section, generatedKey), ",") {
		name = strings.TrimSpace(name)
		if diff, inst, ok := notes.SectionParts(name); ok && diff != difficultyExpert && notes.Reducible(inst) {
			sections = append(sections, name)
		}
	}

	return sections
}

// generateInDir generates the lower difficulties a song folder's notes file lacks, first removing any a
// previous generation added so a newer generator replaces them. It returns the sections generated.
func generateInDir(dir string) ([]string, error) {
	notesPath, _ := findNotes(dir)
	if notesPath == "" {
		return nil, model.ErrSongNoChart
	}

	data, err := os.ReadFile(notesPath)
	if err != nil {
		return nil, fmt.Errorf("read chart: %w", err)
	}

	iniPath, _ := findFold(dir, songINI)

	previous, err := readGenerated(iniPath)
	if err != nil {
		return nil, err
	}

	original, err := notes.RemoveSections(data, previous)
	if err != nil {
		return nil, fmt.Errorf("remove generated difficulties: %w", err)
	}

	generated, added, err := reduceNotes(original)
	if err != nil {
		return nil, err
	}

	// Marker first: a stale marker is tolerated, but sections written without one pass as hand-charted.
	if !slices.Equal(added, previous) {
		if err = writeGenerated(iniPath, added); err != nil {
			return nil, err
		}
	}

	if !bytes.Equal(generated, data) {
		if err = writeFileAtomic(notesPath, generated); err != nil {
			return nil, fmt.Errorf("write chart: %w", err)
		}
	}

	return added, nil
}

// generateRows (re)generates difficulties for every active song in a library that lacks some or has
// generated ones, which picks up a newer generator.
func (s *Service) generateRows(ctx context.Context, library *model.Library, onProgress model.ProgressFunc) error {
	songs, err := s.songRows(ctx, library.ID, new(false))
	if err != nil {
		return err
	}

	songs = slices.DeleteFunc(songs, func(song *model.Song) bool { return !lacksDifficulties(song) && len(song.Generated) == 0 })

	return s.eachSong(songs, "given difficulties", onProgress, func(song *model.Song) error {
		_, err := s.generateSongDifficulties(ctx, library, song)

		return err
	})
}

// generateSongDifficulties (re)generates a song row's missing difficulties and records the result.
func (s *Service) generateSongDifficulties(ctx context.Context, library *model.Library, song *model.Song) ([]string, error) {
	dir, err := songAbsDir(library, song)
	if err != nil {
		return nil, err
	}

	added, err := generateInDir(dir)
	if err != nil {
		return nil, err
	}

	return added, s.recordCharts(ctx, song, dir, added)
}

// generateStaged generates the missing difficulties of every song staged under root, for ingest. A song
// that can't be given them is left as it came.
func (s *Service) generateStaged(root string) {
	iniPaths, err := findSongINIs(root)
	if err != nil {
		s.logger.Warn().Err(err).Str("path", root).Msg("Failed to find staged songs to generate difficulties for")

		return
	}

	for _, iniPath := range iniPaths {
		if _, err = generateInDir(filepath.Dir(iniPath)); err != nil && !errors.Is(err, model.ErrSongNoChart) {
			s.logger.Warn().Err(err).Str("path", iniPath).Msg("Failed to generate difficulties")
		}
	}
}

// lacksDifficulties reports whether generating has anything to add to a song: a 5-fret part with Expert
// but not every lower difficulty.
func lacksDifficulties(song *model.Song) bool {
	if !song.HasNotesChart && !song.HasNotesMid {
		return false
	}

	for inst, diffs := range song.Instruments {
		if notes.Reducible(inst) && model.HasDifficulty(diffs, difficultyExpert) && len(diffs) < len(notes.Difficulties) {
			return true
		}
	}

	return false
}

// matchGenerated makes a song folder's generated difficulties match its owner's: regenerated when the
// owner generated any, otherwise removed, even ones this client's generateDifficulties added, so the copy
// still matches its owner's chart.
func matchGenerated(dir string, owner []string) error {
	var err error

	if len(owner) > 0 {
		_, err = generateInDir(dir)
	} else {
		_, err = removeGeneratedInDir(dir)
	}

	// A song without a notes file has no generated difficulties to match.
	if err != nil && !errors.Is(err, model.ErrSongNoChart) {
		return err
	}

	return nil
}

// readGenerated returns the sections a song.ini marks as generated.
func readGenerated(iniPath string) ([]string, error) {
	cfg, err := loadSongINI(iniPath)
	if err != nil {
		return nil, err
	}

	return generatedSections(songSection(cfg)), nil
}

// recordCharts re-reads a song row's notes file into its instruments and stores them with the sections
// generated.
func (s *Service) recordCharts(ctx context.Context, song *model.Song, dir string, generated []string) error {
	notesPath, _ := findNotes(dir)

	var sequences map[string]map[string]string

	if notesPath != "" {
		var err error
		if sequences, err = notes.Sequences(notesPath); err != nil {
			return fmt.Errorf("read chart: %w", err)
		}
	}

	raw, err := json.Marshal(chartedDifficulties(sequences))
	if err != nil {
		return fmt.Errorf("marshal instruments: %w", err)
	}

	// A share serves this hash, and clients compare their copies with it.
	hash := chartHash(notesPath)

	// The chart on disk has changed, so its row is written even when the caller gives up.
	ctx = context.WithoutCancel(ctx)

	// The row is re-read so a library-wide run, working from an old snapshot, never reverts what changed
	// meanwhile (an allowlist, an archive move).
	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		fresh, err := tx.FindSongByID(ctx, song.ID)
		if err != nil {
			return err
		}

		fresh.RawInstruments, fresh.HasValidDifficulty, fresh.Generated, fresh.ChartHash = string(raw), len(sequences) > 0, generated, hash

		return tx.UpdateSong(ctx, fresh)
	}); err != nil {
		return fmt.Errorf("update database: %w", err)
	}

	song.RawInstruments, song.HasValidDifficulty, song.Generated, song.ChartHash = string(raw), len(sequences) > 0, generated, hash

	return nil
}

// reduceNotes is notes.Reduce, turning a panic into an error: a chart that trips the generator fails its own
// song, not a library-wide run or the app.
func reduceNotes(data []byte) ([]byte, []string, error) {
	var panicked any

	generated, added, err := func() ([]byte, []string, error) {
		defer func() { panicked = recover() }()

		return notes.Reduce(data)
	}()

	if panicked != nil {
		return nil, nil, fmt.Errorf("generate difficulties: %v", panicked)
	}

	if err != nil {
		return nil, nil, fmt.Errorf("generate difficulties: %w", err)
	}

	return generated, added, nil
}

// removeGeneratedInDir takes the sections song.ini marks as generated back out of a song folder's notes
// file, returning those removed.
func removeGeneratedInDir(dir string) ([]string, error) {
	iniPath, _ := findFold(dir, songINI)

	generated, err := readGenerated(iniPath)
	if err != nil || len(generated) == 0 {
		return nil, err
	}

	// A chart that's gone has nothing to remove, but the stale marker still goes.
	if notesPath, _ := findNotes(dir); notesPath != "" {
		data, err := os.ReadFile(notesPath)
		if err != nil {
			return nil, fmt.Errorf("read chart: %w", err)
		}

		original, err := notes.RemoveSections(data, generated)
		if err != nil {
			return nil, fmt.Errorf("remove generated difficulties: %w", err)
		}

		if err = writeFileAtomic(notesPath, original); err != nil {
			return nil, fmt.Errorf("write chart: %w", err)
		}
	}

	if err = writeGenerated(iniPath, nil); err != nil {
		return nil, err
	}

	return generated, nil
}

// removeGeneratedRows removes the generated difficulties of every active song in a library.
func (s *Service) removeGeneratedRows(ctx context.Context, library *model.Library, onProgress model.ProgressFunc) error {
	songs, err := s.songRows(ctx, library.ID, new(false))
	if err != nil {
		return err
	}

	songs = slices.DeleteFunc(songs, func(song *model.Song) bool { return len(song.Generated) == 0 })

	return s.eachSong(songs, "cleared of generated difficulties", onProgress, func(song *model.Song) error {
		return s.removeSongGenerated(ctx, library, song)
	})
}

// removeSongGenerated removes a song row's generated difficulties and records the result.
func (s *Service) removeSongGenerated(ctx context.Context, library *model.Library, song *model.Song) error {
	dir, err := songAbsDir(library, song)
	if err != nil {
		return err
	}

	removed, err := removeGeneratedInDir(dir)
	if err != nil || len(removed) == 0 && len(song.Generated) == 0 {
		return err
	}

	return s.recordCharts(ctx, song, dir, nil)
}

// writeGenerated records the generated sections in song.ini, dropping the key when there are none.
func writeGenerated(iniPath string, sections []string) error {
	cfg, err := loadSongINI(iniPath)
	if err != nil {
		return err
	}

	section := songSection(cfg)

	switch key := iniKey(section, generatedKey); {
	case len(sections) > 0:
		setINIValue(section, generatedKey, strings.Join(sections, ","))
	case key != nil:
		section.DeleteKey(key.Name())
	default:
		return nil
	}

	return saveSongINI(cfg, iniPath)
}
