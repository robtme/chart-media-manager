package logic

import (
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

// Generating marks the sections in song.ini, regenerating replaces rather than repeats them, and
// removing them restores the chart exactly.
func TestGenerateSongDifficulties(t *testing.T) {
	ctx := context.Background()
	s, lib := newTestService(t)
	dir := filepath.Join(lib.Path, "Magnetic")

	writeExpertOnlySong(t, dir, "Magnetic")

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	song := onlySong(t, s, lib.ID)

	for range 2 {
		added, err := s.GenerateSongDifficulties(ctx, lib.ID, song.ID)
		if err != nil || !slices.Equal(added, allGenerated) {
			t.Fatalf("GenerateSongDifficulties = %v, %v; want %v", added, err, allGenerated)
		}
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
		t.Errorf("row generated %v, instruments %v; want every lower Single difficulty", got.Generated, got.Instruments)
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
		t.Errorf("row generated %v, instruments %v; want only Expert", got.Generated, got.Instruments)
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
