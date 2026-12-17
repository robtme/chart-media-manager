package logic

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/robtme/chart-media-manager/pkg/model"
	"gopkg.in/ini.v1"
)

func TestUpdateMetadataAfterDownload(t *testing.T) {
	s := &Service{}

	result := model.SearchResult{
		Artist:  "Artist Name",
		Title:   "Song Title",
		Album:   "Album Name",
		Charter: "Charter Name",
	}

	full := map[string]string{
		"artist":  "Artist Name",
		"name":    "Song Title",
		"album":   "Album Name",
		"charter": "Charter Name",
	}

	// A nil expected means the download has no chart: it fails, and no song.ini may be written.
	tests := []struct {
		expected map[string]string
		files    map[string]string
		iniPath  string
		name     string
		result   model.SearchResult
		listing  model.Listing
	}{
		{
			name:     "Missing song.ini next to chart",
			files:    map[string]string{"notes.chart": ""},
			iniPath:  "song.ini",
			result:   result,
			expected: full,
		},
		{
			name:     "Missing song.ini nested chart",
			files:    map[string]string{"Pack/Song/notes.mid": ""},
			iniPath:  "Pack/Song/song.ini",
			result:   result,
			expected: full,
		},
		{
			name: "Partial song.ini",
			files: map[string]string{"song.ini": `[song]
artist = Artist Name
`},
			iniPath: "song.ini",
			result: model.SearchResult{
				Artist:  "Different Artist", // Should NOT overwrite.
				Title:   "Song Title",
				Album:   "Album Name",
				Charter: "Charter Name",
			},
			expected: full,
		},
		{
			name: "Empty values in song.ini",
			files: map[string]string{"song.ini": `[song]
artist =
name =
`},
			iniPath:  "song.ini",
			result:   result,
			expected: full,
		},
		{
			// Filled as lowercase duplicates, the empty originals would remain, and reads return them first.
			name: "Empty capitalized keys",
			files: map[string]string{"song.ini": `[song]
Artist =
Name =
`},
			iniPath:  "song.ini",
			result:   result,
			expected: full,
		},
		{
			name:     "Nested song.ini is updated in place",
			files:    map[string]string{"Song/song.ini": "[song]\n", "Song/notes.chart": ""},
			iniPath:  "Song/song.ini",
			result:   result,
			expected: full,
		},
		{
			name: "Values with comment characters survive",
			files: map[string]string{"song.ini": `[song]
name = Track #9; live
`},
			iniPath: "song.ini",
			result:  result,
			expected: map[string]string{
				"name":   "Track #9; live",
				"artist": "Artist Name",
			},
		},
		{
			// Unlike the metadata, the chart's origin replaces what a stale copy recorded.
			name: "Origin is recorded and overwrites",
			files: map[string]string{"song.ini": `[song]
cmm_download_url = https://old.example/gone
`},
			iniPath: "song.ini",
			result:  model.SearchResult{Title: "T"},
			listing: model.Listing{Source: model.SourceChorus, HostURL: "https://drive.google.com/file/d/abc", MD5: "125578d1"},
			expected: map[string]string{
				downloadHashKey:   "125578d1",
				downloadSourceKey: string(model.SourceChorus),
				downloadURLKey:    "https://drive.google.com/file/d/abc",
			},
		},
		{
			name:    "No chart, no song.ini",
			files:   map[string]string{"readme.txt": "hi"},
			iniPath: "song.ini",
			result:  model.SearchResult{Artist: "A", Title: "T"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			destDir := t.TempDir()

			for rel, content := range tt.files {
				path := filepath.Join(destDir, rel)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatalf("create dir: %v", err)
				}

				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatalf("write %s: %v", rel, err)
				}
			}

			// A download with nothing indexable must fail rather than count as completed.
			if err := s.updateMetadataAfterDownload(destDir, tt.result, tt.listing); (err != nil) != (tt.expected == nil) {
				t.Fatalf("err = %v, want an error only when there's no chart", err)
			}

			if tt.expected == nil {
				if _, err := os.Stat(filepath.Join(destDir, tt.iniPath)); err == nil {
					t.Fatal("song.ini created for a download with no chart")
				}

				return
			}

			cfg, err := ini.LoadSources(ini.LoadOptions{IgnoreInlineComment: true}, filepath.Join(destDir, tt.iniPath))
			if err != nil {
				t.Fatalf("load updated song.ini: %v", err)
			}

			section := cfg.Section("song")

			for k, v := range tt.expected {
				if actual := iniValue(section, k); actual != v {
					t.Errorf("%s = %q, want %q", k, actual, v)
				}
			}
		})
	}

	t.Run("unreadable or unwritable song.ini fails the download", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("permissions aren't enforced here")
		}

		// Each case makes the song.ini unreadable, or else the folder unwritable.
		tests := []struct {
			name       string
			unreadable bool
		}{
			{name: "unreadable", unreadable: true},
			{name: "unwritable folder"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				iniPath := filepath.Join(dir, songINI)

				if err := os.WriteFile(iniPath, []byte("[song]\nname = A\n"), 0o644); err != nil {
					t.Fatal(err)
				}

				locked, mode := dir, os.FileMode(0o555)
				if tt.unreadable {
					locked, mode = iniPath, 0o000
				}

				if err := os.Chmod(locked, mode); err != nil {
					t.Fatal(err)
				}

				t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

				if err := s.updateMetadataAfterDownload(dir, model.SearchResult{Artist: "Artist"}, model.Listing{}); err == nil {
					t.Fatal("updateMetadataAfterDownload succeeded, want the download to fail")
				}
			})
		}
	})
}

func TestDownloadSongs(t *testing.T) {
	s, _ := newTestService(t)

	for range 5 {
		// An unknown library fails fast, which is all the pool mechanics need.
		s.DownloadSongs("missing-library", []model.SearchResult{{Artist: "A", Title: "T", Listings: []model.Listing{{Source: model.SourceChorus}}}})
	}

	deadline := time.Now().Add(5 * time.Second)

	for {
		s.downloadMu.RLock()
		workers := s.downloadWorkers
		pending := 0

		for _, job := range s.downloadJobs {
			if !job.Finished() {
				pending++
			}
		}
		s.downloadMu.RUnlock()

		if workers == 0 && pending == 0 {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("workers=%d pending=%d after 5s", workers, pending)
		}

		time.Sleep(10 * time.Millisecond)
	}

	for _, job := range s.FindDownloadQueue() {
		if job.Status != model.DownloadStatusFailed {
			t.Errorf("job %s status = %s, want failed", job.ID, job.Status)
		}
	}
}

// A job's size is every byte its download read, summed across reads.
func TestDownloadSong(t *testing.T) {
	tests := []struct {
		name     string
		body     []byte
		fallback bool
	}{
		{name: "one read", body: []byte("this is not a zip file but it is long enough to pass the check")},
		{name: "many reads", body: bytes.Repeat([]byte("song bytes "), 10_000)},
		// A fallback stands in for the user's pick, so a game package it can't check is refused.
		{name: "fallback game package", body: []byte("not a Clone Hero chart, just package bytes"), fallback: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/gone" {
					http.NotFound(w, r)

					return
				}

				_, _ = w.Write(tt.body)
			}))
			defer server.Close()

			listings := []model.Listing{{DownloadURL: server.URL, Source: model.SourceRhythmVerse}}
			if tt.fallback {
				listings = append([]model.Listing{{DownloadURL: server.URL + "/gone", Source: model.SourceRhythmVerse}}, listings...)
			}

			s := &Service{hostClient: server.Client(), httpClient: server.Client()}
			job := &model.DownloadJob{
				Result: model.SearchResult{Listings: listings, Title: "archive.bin"},
				Source: model.SourceRhythmVerse,
			}

			_, err := s.downloadSong(context.Background(), job, filepath.Join(t.TempDir(), "song"))
			if (err != nil) != tt.fallback {
				t.Fatalf("downloadSong error = %v, want an error only for the fallback package", err)
			}

			if !tt.fallback && job.Size != int64(len(tt.body)) {
				t.Errorf("job size = %d, want %d", job.Size, len(tt.body))
			}
		})
	}
}

func TestDownloadListings(t *testing.T) {
	drive := "https://drive.google.com/file/d/abc"
	tests := []struct {
		name     string
		listings []model.Listing
		want     []string
	}{
		{
			name: "links an earlier listing tries are left out",
			listings: []model.Listing{
				{SourceID: "chorus", Source: model.SourceChorus, DownloadURL: "https://mirror/abc", HostURL: drive},
				{SourceID: "same-drive", Source: model.SourceRhythmVerse, DownloadURL: drive},
				{SourceID: "other", Source: model.SourceRhythmVerse, DownloadURL: "https://mega.nz/file/x"},
				{SourceID: "same-mega", Source: model.SourceRhythmVerse, DownloadURL: "https://mega.nz/file/x"},
			},
			want: []string{"chorus", "other"},
		},
		{
			name: "a host link the mirror won't try is kept",
			listings: []model.Listing{
				{SourceID: "chorus", Source: model.SourceChorus, DownloadURL: "https://mirror/abc", HostURL: "http://drive.example/x"},
				{SourceID: "same-link", Source: model.SourceRhythmVerse, DownloadURL: "http://drive.example/x"},
			},
			want: []string{"chorus", "same-link"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, listing := range downloadListings(tt.listings) {
				got = append(got, listing.SourceID)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("downloadListings = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPruneFinishedDownloads(t *testing.T) {
	jobs := []*model.DownloadJob{{ID: "pending", Status: model.DownloadStatusPending}}
	for i := range maxFinishedDownloads + 5 {
		jobs = append(jobs, &model.DownloadJob{ID: strconv.Itoa(i), Status: model.DownloadStatusCompleted})
	}

	pruned := pruneFinishedDownloads(jobs)

	if len(pruned) != maxFinishedDownloads+1 || pruned[0].ID != "pending" || pruned[1].ID != "5" {
		t.Fatalf("pruned to %d jobs starting %s,%s, want the pending job plus the newest %d finished", len(pruned), pruned[0].ID, pruned[1].ID, maxFinishedDownloads)
	}
}

func TestRetryDownloads(t *testing.T) {
	s, lib := newTestService(t)

	// Stopped first, so queued jobs stay pending instead of downloading.
	s.cancel()

	changes := 0
	s.OnDownloadsChanged(func() { changes++ })

	s.DownloadSongs(lib.ID, []model.SearchResult{{Artist: "A", Title: "T", Listings: []model.Listing{{Source: model.SourceChorus}}}})

	s.downloadMu.Lock()
	job := s.downloadJobs[0]
	job.Status, job.Message = model.DownloadStatusFailed, "boom"
	s.downloadMu.Unlock()

	s.RetryDownloads([]string{job.ID})

	if queue := s.FindDownloadQueue(); queue[0].Status != model.DownloadStatusPending || queue[0].Message != "" {
		t.Errorf("job after retry = %+v, want pending with no message", queue[0])
	}

	if changes < 2 {
		t.Errorf("listener called %d times, want once per change", changes)
	}
}

func TestFindDownloadQueue(t *testing.T) {
	s, _ := newTestService(t)

	s.downloadJobs = []*model.DownloadJob{
		{ID: "pending", Status: model.DownloadStatusPending},
		{ID: "running", Status: model.DownloadStatusInProgress},
		{ID: "converting", Status: model.DownloadStatusConverting},
		{ID: "done", Status: model.DownloadStatusCompleted},
		{ID: "failed", Status: model.DownloadStatusFailed},
	}

	want := map[string]bool{"pending": true, "running": true, "converting": true, "done": false, "failed": false}

	for _, job := range s.FindDownloadQueue() {
		if job.Active != want[job.ID] {
			t.Errorf("job %s active = %v, want %v", job.ID, job.Active, want[job.ID])
		}
	}
}
