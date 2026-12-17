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
		Fingerprint: latestFingerprint(settings),
		Pages:       1,
		Results:     []model.SearchResult{{Listings: []model.Listing{{Source: model.SourceChorus, SourceID: "1"}}, Title: "Wall", Artist: "Good Kid"}},
		SearchedAt:  time.Now(),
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

func TestReadLatestCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "latest-charts.json")
	if err := writeLatestCache(path, &latestCharts{Results: []model.SearchResult{{Title: "Wall"}}}); err != nil {
		t.Fatal(err)
	}

	if cached := readLatestCache(path); cached != nil {
		t.Fatalf("readLatestCache = %+v, want a cold start for results without listings", cached)
	}
}
