package logic

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestMeetsBitrateRequirement(t *testing.T) {
	thresholds := map[string]int{
		"vorbis": 128,
		"opus":   96,
	}

	tests := []struct {
		minBitrates map[string]int
		name        string
		song        model.Song
		wantMet     bool
	}{
		{
			name:        "below threshold fails",
			minBitrates: thresholds,
			song:        model.Song{AudioCodec: "vorbis", AudioBitrate: 96},
			wantMet:     false,
		},
		{
			name:        "at threshold passes",
			minBitrates: thresholds,
			song:        model.Song{AudioCodec: "vorbis", AudioBitrate: 128},
			wantMet:     true,
		},
		{
			name:        "above threshold passes",
			minBitrates: thresholds,
			song:        model.Song{AudioCodec: "opus", AudioBitrate: 160},
			wantMet:     true,
		},
		{
			name:        "no threshold configured for codec passes",
			minBitrates: thresholds,
			song:        model.Song{AudioCodec: "mp3", AudioBitrate: 64},
			wantMet:     true,
		},
		{
			name:        "unknown bitrate passes",
			minBitrates: thresholds,
			song:        model.Song{AudioCodec: "vorbis", AudioBitrate: 0},
			wantMet:     true,
		},
		{
			name:        "no thresholds configured passes",
			minBitrates: map[string]int{},
			song:        model.Song{AudioCodec: "vorbis", AudioBitrate: 32},
			wantMet:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			met, reason := meetsBitrateRequirement(&model.Settings{MinBitrates: tt.minBitrates}, &tt.song)
			if met != tt.wantMet {
				t.Errorf("meetsBitrateRequirement() met = %v, want %v (reason %q)", met, tt.wantMet, reason)
			}

			if !met && reason == "" {
				t.Error("expected a non-empty reason when the gate fails")
			}
		})
	}
}

func TestProcessINIFile(t *testing.T) {
	metadata := model.Song{
		Artist: "100 gecs",
		Name:   "800db cloud",
		Album:  "1000 gecs",
		Genre:  "Electronic",
		Year:   "2019",
		Icon:   "custom",
	}

	tests := []struct {
		name    string
		content string
		// chart is written beside song.ini as notes.chart when set.
		chart    string
		expected model.Song
	}{
		{
			name: "Standard [song] section",
			content: `
[song]
artist = 100 gecs
name = 800db cloud
album = 1000 gecs
genre = Electronic
year = 2019
icon = custom
`,
			expected: metadata,
		},
		{
			name: "No section (default)",
			content: `
artist = 100 gecs
name = 800db cloud
album = 1000 gecs
genre = Electronic
year = 2019
icon = custom
`,
			expected: metadata,
		},
		{
			name: "Case insensitive and spaces",
			content: `
[Song]
Artist = 100 gecs
Name = 800db cloud
Album = 1000 gecs
Genre = Electronic
Year = 2019
Icon = custom
`,
			expected: metadata,
		},
		{
			// Common in official charts, so not flagged.
			name: "Two identical difficulties",
			content: `[song]
artist = Test Artist
name = Test Song
`,
			chart: `[ExpertSingle]
{
  0 = N 0 0
}
[HardSingle]
{
  0 = N 0 0
}
`,
			expected: model.Song{Artist: "Test Artist", Name: "Test Song", HasValidDifficulty: true},
		},
		{
			// Sections with only star power are uncharted, not three identical difficulties.
			name: "Star power only sections",
			content: `[song]
artist = Test Artist
name = Test Song
`,
			chart: `[ExpertSingle]
{
  0 = N 0 0
}
[EasyDrums]
{
  0 = S 2 100
}
[MediumDrums]
{
  0 = S 2 100
}
[HardDrums]
{
  0 = S 2 100
}
`,
			expected: model.Song{Artist: "Test Artist", Name: "Test Song", HasValidDifficulty: true},
		},
		{
			name: "Identical notes",
			content: `[song]
artist = Test Artist
name = Test Song
`,
			chart: `[ExpertSingle]
{
  0 = N 0 0
}
[HardSingle]
{
  0 = N 0 0
}
[MediumSingle]
{
  0 = N 0 0
}
`,
			expected: model.Song{
				Artist:             "Test Artist",
				Name:               "Test Song",
				HasValidDifficulty: true,
				IdenticalNotes:     map[string][]string{"Single": {"Expert", "Hard", "Medium"}},
			},
		},
	}

	s := &Service{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()

			iniPath := filepath.Join(tmpDir, "song.ini")
			if err := os.WriteFile(iniPath, []byte(tt.content), 0o644); err != nil {
				t.Fatalf("write song.ini: %v", err)
			}

			if tt.chart != "" {
				if err := os.WriteFile(filepath.Join(tmpDir, "notes.chart"), []byte(tt.chart), 0o644); err != nil {
					t.Fatalf("write notes.chart: %v", err)
				}
			}

			song := s.processINIFile(iniPath)
			if song == nil {
				t.Fatal("expected song to be processed, got nil")
			}

			if song.Artist != tt.expected.Artist {
				t.Errorf("expected artist '%s', got '%s'", tt.expected.Artist, song.Artist)
			}

			if song.Name != tt.expected.Name {
				t.Errorf("expected name '%s', got '%s'", tt.expected.Name, song.Name)
			}

			if song.Album != tt.expected.Album {
				t.Errorf("expected album '%s', got '%s'", tt.expected.Album, song.Album)
			}

			if song.Genre != tt.expected.Genre {
				t.Errorf("expected genre '%s', got '%s'", tt.expected.Genre, song.Genre)
			}

			if song.Year != tt.expected.Year {
				t.Errorf("expected year '%s', got '%s'", tt.expected.Year, song.Year)
			}

			if song.Icon != tt.expected.Icon {
				t.Errorf("expected icon '%s', got '%s'", tt.expected.Icon, song.Icon)
			}

			if song.HasValidDifficulty != tt.expected.HasValidDifficulty {
				t.Errorf("expected HasValidDifficulty %v, got %v", tt.expected.HasValidDifficulty, song.HasValidDifficulty)
			}

			for _, diffs := range song.IdenticalNotes {
				slices.Sort(diffs)
			}

			if !maps.EqualFunc(song.IdenticalNotes, tt.expected.IdenticalNotes, slices.Equal) {
				t.Errorf("expected IdenticalNotes %v, got %v", tt.expected.IdenticalNotes, song.IdenticalNotes)
			}
		})
	}

	// A sparse Expert part reduces to identical lower difficulties; generated ones must not get the song
	// flagged (and so archived) for identical notes.
	t.Run("generated sections skip identical notes", func(t *testing.T) {
		dir := t.TempDir()
		sparse := "[Song]\n{\n  Resolution = 192\n}\n[SyncTrack]\n{\n  0 = B 60000\n}\n[ExpertSingle]\n{\n" +
			"  0 = N 0 0\n  768 = N 1 0\n  1536 = N 0 0\n  2304 = N 1 0\n  3072 = N 0 0\n}\n"

		writeChartSong(t, dir, "[song]\nname = Sparse\nartist = ILLIT\n", sparse)

		if added, err := generateInDir(dir); err != nil || !slices.Equal(added, allGenerated) {
			t.Fatalf("generateInDir = %v, %v; want %v", added, err, allGenerated)
		}

		if song := (&Service{}).processINIFile(filepath.Join(dir, songINI)); len(song.IdenticalNotes) > 0 {
			t.Errorf("identical notes = %v, want none from generated sections", song.IdenticalNotes)
		}
	})

	t.Run("unreadable chart skips the song", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("permissions aren't enforced here")
		}

		dir := t.TempDir()
		iniPath := filepath.Join(dir, "song.ini")
		chartPath := filepath.Join(dir, "notes.chart")

		if err := os.WriteFile(iniPath, []byte("[song]\nname = A\nartist = B\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(chartPath, []byte("[ExpertSingle]\n{\n  0 = N 0 0\n}\n"), 0o000); err != nil {
			t.Fatal(err)
		}

		if song := (&Service{}).processINIFile(iniPath); song != nil {
			t.Fatalf("song = %+v, want nil so a read error never reads as a chartless song", song)
		}
	})

	t.Run("malformed midi is a song with no valid difficulty", func(t *testing.T) {
		dir := t.TempDir()
		iniPath := filepath.Join(dir, "song.ini")

		if err := os.WriteFile(iniPath, []byte("[song]\nname = A\nartist = B\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, "notes.mid"), []byte("not a midi file"), 0o644); err != nil {
			t.Fatal(err)
		}

		song := (&Service{}).processINIFile(iniPath)
		if song == nil || !song.HasNotesMid || song.HasValidDifficulty {
			t.Fatalf("song = %+v, want a song with notes.mid and no valid difficulty", song)
		}
	})
}

// A server mirror with no sync folder resolved to the process cwd, so a global scan walked it.
func TestScanLibrary(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	cwd := t.TempDir()
	t.Chdir(cwd)

	desktopINI := filepath.Join(cwd, "desktop.ini")
	if err := os.WriteFile(desktopINI, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	mirror := &model.Library{Name: "Mirror", Type: model.LibraryServer, ServerID: "server", ServerLibraryID: "lib"}
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, mirror) }); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ScanLibrary(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(desktopINI); err != nil {
		t.Fatalf("scan touched the working directory: %v", err)
	}
}

func TestInvalidReason(t *testing.T) {
	// Identical notes on an ignored instrument don't make a song invalid; the reason lists only the rest.
	t.Run("identical notes", func(t *testing.T) {
		song := &model.Song{
			HasNotesChart:      true,
			HasValidDifficulty: true,
			IdenticalNotes: map[string][]string{
				"Keyboard": {"Expert", "Hard", "Medium"},
				"Single":   {"Expert", "Hard", "Medium"},
			},
		}

		tests := []struct {
			name    string
			want    string
			ignored []string
		}{
			{name: "nothing ignored", want: invalidDifficultyReason + "identical notes across difficulties for: Guitar (Medium, Hard, Expert), Keys (Medium, Hard, Expert)"},
			{name: "keys ignored", ignored: []string{"keys"}, want: invalidDifficultyReason + "identical notes across difficulties for: Guitar (Medium, Hard, Expert)"},
			{name: "all ignored", ignored: []string{"Keyboard", "Single"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := invalidReason(&model.Settings{IdenticalNotesIgnored: tt.ignored}, song); got != tt.want {
					t.Fatalf("invalidReason = %q, want %q", got, tt.want)
				}
			})
		}
	})

	t.Run("chart faults come before requirements", func(t *testing.T) {
		song := &model.Song{HasNotesChart: true, HasValidDifficulty: false}
		settings := &model.Settings{MinRequirements: []model.InstrumentRequirement{{Instrument: "Single", MinDifficulty: "Expert"}}}

		if got := invalidReason(settings, song); !strings.HasPrefix(got, invalidDifficultyReason) {
			t.Fatalf("invalidReason = %q, want a chart fault so the chart is blocklisted whatever the requirements", got)
		}
	})
}

func TestCollectScanFiles(t *testing.T) {
	root := t.TempDir()

	for _, dir := range []string{"Song", "Archive/Song", ".cmm-move-123/Song", "Pack/.cmm-extract-1/Song"} {
		writeSong(t, filepath.Join(root, dir), "[song]\n")
	}

	tests := []struct {
		name    string
		skipDir string
		want    []string
	}{
		{name: "leftover scratch folders are never indexed", want: []string{"Archive/Song/song.ini", "Song/song.ini"}},
		{name: "archive root is skipped", skipDir: filepath.Join(root, "Archive"), want: []string{"Song/song.ini"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, _, err := (&Service{}).collectScanFiles(root, tt.skipDir, false)
			if err != nil {
				t.Fatal(err)
			}

			var got []string

			for _, file := range found {
				rel, _ := filepath.Rel(root, file.path)
				got = append(got, filepath.ToSlash(rel))
			}

			slices.Sort(got)

			if !slices.Equal(got, tt.want) {
				t.Errorf("found %v, want %v", got, tt.want)
			}
		})
	}
}
