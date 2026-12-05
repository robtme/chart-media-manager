package logic

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// A cache saved by an earlier run is served straight away, without waiting on the sources.
func TestLatestCharts(t *testing.T) {
	s, _ := newTestService(t)
	s.latestPath = filepath.Join(t.TempDir(), "latest-charts.json")
	settings := s.settings.Load()

	saved := &latestCharts{
		FetchedAt:   time.Now(),
		Fingerprint: latestFingerprint(settings),
		Results:     []model.SearchResult{{Source: model.SourceChorus, SourceID: "1", Title: "Wall", Artist: "Good Kid"}},
		Pages:       1,
	}
	if err := writeLatestCache(s.latestPath, saved); err != nil {
		t.Fatal(err)
	}

	res, err := s.LatestCharts(context.Background(), model.SearchScope{}, false)
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Results) != 1 || res.Results[0].Title != "Wall" {
		t.Fatalf("results = %+v, want the cached chart", res.Results)
	}

	changed := *settings
	changed.MinRequirements = []model.InstrumentRequirement{{Instrument: "Drums", MinDifficulty: "Expert"}}

	if latestFingerprint(&changed) == saved.Fingerprint {
		t.Fatal("changing requirements kept the fingerprint, so a stale cache would be served")
	}
}
