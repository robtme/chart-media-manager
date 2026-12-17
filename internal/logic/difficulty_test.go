package logic

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
	"gopkg.in/ini.v1"
)

const expertOnlyChart = "[Song]\n{\n  Resolution = 192\n}\n[ExpertSingle]\n{\n  0 = N 0 0\n  192 = N 4 0\n}\n"

var allGenerated = []string{"HardSingle", "MediumSingle", "EasySingle"}

// expertOnlyMIDI is a notes.mid at 192 ticks per beat with Expert guitar only: green, then orange a beat
// later, on running status.
var expertOnlyMIDI = []byte{
	'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 1, 0, 1, 0, 192,
	'M', 'T', 'r', 'k', 0, 0, 0, 34,
	0x00, 0xFF, 0x03, 11, 'P', 'A', 'R', 'T', ' ', 'G', 'U', 'I', 'T', 'A', 'R',
	0x00, 0x90, 96, 100,
	0x81, 0x40, 100, 100,
	0x10, 0x80, 96, 0,
	0x00, 100, 0,
	0x00, 0xFF, 0x2F, 0x00,
}

// writeExpertOnlySong writes a song whose chart has only Expert guitar.
func writeExpertOnlySong(t *testing.T, dir string, name string) {
	t.Helper()

	writeChartSong(t, dir, "[song]\nname = "+name+"\nartist = ILLIT\n", expertOnlyChart)
}

// onlySong returns a library's one active song.
func onlySong(t *testing.T, s *Service, libraryID string) *model.Song {
	t.Helper()

	live, _ := songCounts(t, s, libraryID)
	if len(live) != 1 {
		t.Fatalf("songs = %d, want 1", len(live))
	}

	return live[0]
}

// generateAll generates a song's difficulties and fails t unless every lower Single difficulty is added.
func generateAll(t *testing.T, s *Service, libraryID string, songID string) {
	t.Helper()

	if added, err := s.GenerateSongDifficulties(context.Background(), libraryID, songID); err != nil || !slices.Equal(added, allGenerated) {
		t.Fatalf("GenerateSongDifficulties = %v, %v, want %v", added, err, allGenerated)
	}
}

func TestGenerateSongDifficulties(t *testing.T) {
	// Generating marks the sections in song.ini, regenerating replaces rather than repeats them, and
	// removing them restores the chart exactly.
	t.Run("notes.chart", func(t *testing.T) {
		ctx := context.Background()
		s, lib := newTestService(t)
		dir := filepath.Join(lib.Path, "Magnetic")

		writeExpertOnlySong(t, dir, "Magnetic")

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		song := onlySong(t, s, lib.ID)

		for range 2 {
			generateAll(t, s, lib.ID, song.ID)
		}

		data, err := os.ReadFile(filepath.Join(dir, "notes.chart"))
		if err != nil {
			t.Fatal(err)
		}

		if n := strings.Count(string(data), "[HardSingle]"); n != 1 {
			t.Errorf("chart has %d HardSingle sections after regenerating, want 1", n)
		}

		if generated, err := readGenerated(filepath.Join(dir, songINI)); err != nil || !slices.Equal(generated, allGenerated) {
			t.Errorf("song.ini marks %v (%v), want %v", generated, err, allGenerated)
		}

		if got := onlySong(t, s, lib.ID); !slices.Equal(got.Generated, allGenerated) || len(got.Instruments["Single"]) != 4 {
			t.Errorf("row generated %v, instruments %v, want every lower Single difficulty", got.Generated, got.Instruments)
		}

		// A share serves the row's hash, so it must follow the rewritten chart.
		if got := onlySong(t, s, lib.ID); got.ChartHash != chartHash(filepath.Join(dir, "notes.chart")) {
			t.Error("row's chart hash is stale after generating")
		}

		if err = s.RemoveSongGeneratedDifficulties(ctx, lib.ID, song.ID); err != nil {
			t.Fatal(err)
		}

		if data, err = os.ReadFile(filepath.Join(dir, "notes.chart")); err != nil || string(data) != expertOnlyChart {
			t.Errorf("chart after removing = %q (%v), want the original", data, err)
		}

		if generated, _ := readGenerated(filepath.Join(dir, songINI)); len(generated) != 0 {
			t.Errorf("song.ini still marks %v", generated)
		}

		if got := onlySong(t, s, lib.ID); len(got.Generated) != 0 || !slices.Equal(got.Instruments["Single"], []string{"Expert"}) {
			t.Errorf("row generated %v, instruments %v, want only Expert", got.Generated, got.Instruments)
		}

		// The marker survives a reindex, as it lives in song.ini.
		if _, err = s.GenerateSongDifficulties(ctx, lib.ID, song.ID); err != nil {
			t.Fatal(err)
		}

		if err = s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		if got := onlySong(t, s, lib.ID); !slices.Equal(got.Generated, allGenerated) {
			t.Errorf("generated after reindex = %v, want %v", got.Generated, allGenerated)
		}
	})

	// Generating fills a notes.mid song's guitar part and removing restores the file byte for byte.
	t.Run("notes.mid", func(t *testing.T) {
		ctx := context.Background()
		s, lib := newTestService(t)
		dir := filepath.Join(lib.Path, "Cherish")
		midPath := filepath.Join(dir, "notes.mid")

		writeSong(t, dir, "[song]\nname = Cherish\nartist = ILLIT\n")

		if err := os.WriteFile(midPath, expertOnlyMIDI, 0o644); err != nil {
			t.Fatal(err)
		}

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		song := onlySong(t, s, lib.ID)
		if !song.CanGenerate {
			t.Error("an Expert-only notes.mid song can't generate")
		}

		generateAll(t, s, lib.ID, song.ID)

		if got := onlySong(t, s, lib.ID); len(got.Instruments["Single"]) != 4 || got.ChartHash != chartHash(midPath) {
			t.Errorf("row instruments %v, hash current %v, want every Single difficulty and the new hash", got.Instruments, got.ChartHash == chartHash(midPath))
		}

		if err := s.RemoveSongGeneratedDifficulties(ctx, lib.ID, song.ID); err != nil {
			t.Fatal(err)
		}

		if data, err := os.ReadFile(midPath); err != nil || !bytes.Equal(data, expertOnlyMIDI) {
			t.Errorf("notes.mid after removing differs from the original (%v)", err)
		}
	})
}

func TestGenerateRows(t *testing.T) {
	ctx := context.Background()
	s, lib := newTestService(t)

	writeExpertOnlySong(t, filepath.Join(lib.Path, "Magnetic"), "Magnetic")
	writeExpertOnlySong(t, filepath.Join(lib.Path, "Tick-Tack"), "Tick-Tack")
	writeSong(t, filepath.Join(lib.Path, "No Chart"), "[song]\nname = No Chart\nartist = ILLIT\n")

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	var progress []string

	if err := s.GenerateLibraryDifficulties(ctx, lib.ID, func(_ int, _ int, song string) { progress = append(progress, song) }); err != nil {
		t.Fatal(err)
	}

	if slices.Sort(progress); !slices.Equal(progress, []string{"Magnetic", "Tick-Tack"}) {
		t.Errorf("generated %v, want only the songs lacking difficulties", progress)
	}

	generated := func() int {
		live, _ := songCounts(t, s, lib.ID)
		n := 0

		for _, song := range live {
			if len(song.Generated) > 0 {
				n++
			}
		}

		return n
	}

	if n := generated(); n != 2 {
		t.Fatalf("songs with generated difficulties = %d, want 2", n)
	}

	if err := s.RemoveLibraryGeneratedDifficulties(ctx, lib.ID, nil); err != nil {
		t.Fatal(err)
	}

	if n := generated(); n != 0 {
		t.Errorf("songs with generated difficulties after removing = %d, want 0", n)
	}
}

// cmm_generated arrives with downloaded songs, so it may only name sections Reduce could have made.
func TestGeneratedSections(t *testing.T) {
	cfg := ini.Empty()
	cfg.Section("song").Key(generatedKey).SetValue("ExpertSingle, HardSingle,SyncTrack,EasyDrums,MediumGHLGuitar,EasyBass")

	if got, want := generatedSections(cfg.Section("song")), []string{"HardSingle", "EasyBass"}; !slices.Equal(got, want) {
		t.Errorf("generatedSections = %v, want %v", got, want)
	}
}
