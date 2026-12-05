package logic

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/robtme/chart-media-manager/internal/domain"
	cmmhttp "github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

// identicalChart has the same notes on three difficulties, which cleanup archives as broken.
const identicalChart = "[ExpertSingle]\n{\n  0 = N 0 0\n}\n[HardSingle]\n{\n  0 = N 0 0\n}\n[MediumSingle]\n{\n  0 = N 0 0\n}\n"

// writeBrokenSong writes a song cleanup archives for identical notes.
func writeBrokenSong(t *testing.T, dir string, name string) {
	t.Helper()

	writeChartSong(t, dir, "[song]\nname = "+name+"\nartist = Artist\ncharter = Charter\n", identicalChart)
}

// A chart cleanup archives as broken stays hidden from searches after its archive is deleted, until a
// restore overrides cleanup. Duplicates are fine charts, so they're never blocklisted.
func TestBlocklist(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()
	writeBrokenSong(t, filepath.Join(lib.Path, "Broken"), "Broken")

	writeSong(t, filepath.Join(lib.Path, "Dup A"), "[song]\nname = Dup\nartist = Artist\n")
	writeSong(t, filepath.Join(lib.Path, "Dup B"), "[song]\nname = Dup\nartist = Artist\n")

	cleanup := func() {
		t.Helper()

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		if err := s.ExecuteCleanup(ctx, []string{lib.ID}, nil); err != nil {
			t.Fatal(err)
		}
	}

	blocklist := func() []*model.BlocklistEntry {
		t.Helper()

		entries, err := s.FindBlocklist(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return entries
	}

	cleanup()

	entries := blocklist()
	if len(entries) != 1 || entries[0].Name != "Broken" || !strings.Contains(entries[0].Reason, "identical notes") {
		t.Fatalf("blocklist = %+v, want only Broken, for identical notes", entries)
	}

	// Matched as search matches duplicates: case and punctuation don't matter, the charter does.
	results := []model.SearchResult{
		{Artist: "artist", Title: "Broken!", Charter: "Charter"},
		{Artist: "Artist", Title: "Broken", Charter: "Someone Else"},
	}
	s.markBlocked(ctx, results)

	if results[0].Blocked == "" || results[1].Blocked != "" {
		t.Fatalf("blocked = %q, %q; want only the first marked", results[0].Blocked, results[1].Blocked)
	}

	_, archived := songCounts(t, s, lib.ID)
	for _, song := range archived {
		if song.Name == "Broken" {
			if err := s.RestoreSong(ctx, lib.ID, song.ID); err != nil {
				t.Fatal(err)
			}
		}
	}

	if entries = blocklist(); len(entries) != 0 {
		t.Fatalf("blocklist after restore = %+v, want empty", entries)
	}

	cleanup()

	if err := s.DeleteAllArchivedSongs(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	if entries = blocklist(); len(entries) != 1 {
		t.Fatalf("blocklist after deleting the archive = %+v, want Broken kept", entries)
	}
}

// Charts a connected server's cleanup blocklisted are hidden from this instance's searches too, until
// they're unblocked on the server.
func TestServerBlocklist(t *testing.T) {
	const token = "secret"

	ctx := context.Background()

	server, serverLib := newTestService(t)
	writeBrokenSong(t, filepath.Join(serverLib.Path, "Broken"), "Broken")

	if err := server.ExecuteCleanup(ctx, []string{serverLib.ID}, nil); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(cmmhttp.New(zerolog.Nop(), server, token).Handler())
	defer srv.Close()

	client, _ := newTestService(t)

	if err := client.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateServer(ctx, &model.Server{ID: "srv", Name: "Server", URL: srv.URL, Token: token})
	}); err != nil {
		t.Fatal(err)
	}

	// A search cancelled mid-fetch mustn't leave the server's blocklist cached as empty.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	client.cachedServerBlocklist(cancelled, "srv")

	results := []model.SearchResult{{Artist: "Artist", Title: "Broken", Charter: "Charter"}}
	if client.markBlocked(ctx, results); results[0].Blocked == "" {
		t.Fatal("chart the server blocklisted not marked blocked")
	}

	blocklist, err := client.FindAllBlocklists(ctx)
	if err != nil || len(blocklist.Entries) != 1 || blocklist.Entries[0].ServerID != "srv" {
		t.Fatalf("blocklist = %+v (%v), want the server's one entry", blocklist, err)
	}

	if err = client.DeleteBlocklistEntry(ctx, "srv", blocklist.Entries[0].Key); err != nil {
		t.Fatal(err)
	}

	results[0].Blocked = ""
	if client.markBlocked(ctx, results); results[0].Blocked != "" {
		t.Fatal("chart still blocked after unblocking it on the server")
	}
}

func TestMarkBlocked(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	// The stored key is one an older normalization wrote; matching goes by the entry's fields.
	entry := &model.BlocklistEntry{CreatedAt: time.Now(), Key: "stale|key|from|an|older|normalization", Artist: "Artist", Name: "Broken", Charter: "Charter", Reason: "identical notes"}
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateBlocklistEntry(ctx, entry) }); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		result model.SearchResult
		want   string
	}{
		{name: "same chart", result: model.SearchResult{Artist: "artist", Title: "Broken!", Charter: "Charter"}, want: "identical notes"},
		{name: "other charter", result: model.SearchResult{Artist: "Artist", Title: "Broken", Charter: "Someone Else"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := []model.SearchResult{tt.result}
			s.markBlocked(ctx, results)

			if results[0].Blocked != tt.want {
				t.Errorf("blocked = %q, want %q", results[0].Blocked, tt.want)
			}
		})
	}
}
