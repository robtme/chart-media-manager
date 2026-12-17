package logic

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/robtme/chart-media-manager/pkg/model"
)

const (
	// latestChartsTTL is how long the newest charts count as fresh. New charts land by the hour.
	latestChartsTTL = time.Hour
	// latestChartsPerSource caps each source's page of newest charts. The search setting can ask for
	// hundreds, which takes Chorus many sequential pages; a browsing feed pages on demand instead.
	latestChartsPerSource = 50
)

// latestCharts is a cached first page of the newest charts, before duplicate flagging. It's kept on disk
// so a restart shows charts straight away. Fingerprint identifies the settings it was fetched under,
// since requirements and rankings shape the results. Unavailable is set only on an uncached page; see
// searchLatest.
type latestCharts struct {
	Fingerprint string               `json:"fingerprint"`
	Pages       int                  `json:"pages"`
	Results     []model.SearchResult `json:"results"`
	SearchedAt  time.Time            `json:"searchedAt"`
	Unavailable []string             `json:"-"`
}

// LatestCharts lists the newest charts from every source, as an empty search would. The first page is
// served from cache, even when stale, while a stale one refreshes in the background; refresh, a settings
// change or an empty cache fetches it first. Duplicate flags are worked out per call, so they follow the
// chosen library and what's been downloaded since.
func (s *Service) LatestCharts(ctx context.Context, scope model.SearchScope, refresh bool) (*model.SearchResponse, error) {
	settings := s.settings.Load()

	// Later pages are rarely visited, so only the first is cached.
	if scope.Page > 1 {
		results, pages, unavailable := s.searchSources(ctx, latestSettings(settings), scope.Page, model.SearchRequest{})

		response := newestFirst(s.finalizeSearchResponse(ctx, scope, results))
		response.Pages = pages
		response.Unavailable = unavailable

		return response, nil
	}

	// A refresh asks for what the sources have now, not what was searched minutes ago.
	if refresh {
		clearCache(s.searchCache)
	}

	fingerprint := latestFingerprint(settings)
	cached := s.cachedLatest()

	switch {
	case refresh || cached == nil || cached.Fingerprint != fingerprint:
		fetched, err := s.searchLatest(ctx, settings, fingerprint)

		switch {
		case err == nil:
			cached = fetched
		case cached != nil && cached.Fingerprint == fingerprint:
			// A failed refresh keeps serving the page it was meant to replace.
			s.logger.Warn().Err(err).Msg("Failed to refresh latest charts; serving the cached page")
		default:
			return nil, err
		}
	case time.Since(cached.SearchedAt) > latestChartsTTL && s.latestRefreshing.CompareAndSwap(false, true):
		s.background.Go(func() {
			defer s.latestRefreshing.Store(false)

			if _, err := s.searchLatest(s.ctx, settings, fingerprint); err != nil {
				s.logger.Warn().Err(err).Msg("Failed to refresh latest charts")
			}
		})
	}

	// finalizeSearchResponse flags duplicates in place, so it works on a copy of the cached page.
	response := newestFirst(s.finalizeSearchResponse(ctx, scope, slices.Clone(cached.Results)))
	response.Pages = cached.Pages
	response.Unavailable = cached.Unavailable

	return response, nil
}

// cachedLatest returns the cached first page, reading it from disk the first time.
func (s *Service) cachedLatest() *latestCharts {
	// A fetch that finished first is newer than the disk copy, so the load doesn't replace it.
	s.latestLoad.Do(func() { s.latest.CompareAndSwap(nil, readLatestCache(s.latestPath)) })

	return s.latest.Load()
}

// searchLatest fetches the first page of the newest charts and caches it in memory and on disk. Fetches
// run one at a time, and a caller that waited on another's takes its result instead of fetching again.
func (s *Service) searchLatest(ctx context.Context, settings *model.Settings, fingerprint string) (*latestCharts, error) {
	started := time.Now()

	s.latestMu.Lock()
	defer s.latestMu.Unlock()

	if cached := s.cachedLatest(); cached != nil && cached.Fingerprint == fingerprint && cached.SearchedAt.After(started) {
		return cached, nil
	}

	results, pages, unavailable := s.searchSources(ctx, latestSettings(settings), 1, model.SearchRequest{})
	if len(results) == 0 {
		return nil, errors.New("no source returned any charts")
	}

	fetched := &latestCharts{SearchedAt: time.Now(), Fingerprint: fingerprint, Results: results, Pages: pages, Unavailable: unavailable}

	// A page missing a source isn't cached, or it would stand in for the full feed until it expires;
	// the next load retries the source instead.
	if len(unavailable) > 0 {
		return fetched, nil
	}

	s.latest.Store(fetched)

	if err := writeLatestCache(s.latestPath, fetched); err != nil {
		s.logger.Debug().Err(err).Msg("Failed to save latest charts cache")
	}

	return fetched, nil
}

// latestFingerprint identifies the settings that shape search results: requirements filter what the
// sources return and decide matches, and rankings set each result's priority. Chorus results carry their
// identical-notes block, judged against the ignored instruments.
func latestFingerprint(settings *model.Settings) string {
	// Marshalling these types can't fail; maps marshal with sorted keys, so equal settings match.
	data, _ := json.Marshal(struct {
		Charters              map[string]int                `json:"charters"`
		Icons                 map[string]int                `json:"icons"`
		Requirements          []model.InstrumentRequirement `json:"requirements"`
		IdenticalNotesIgnored []string                      `json:"identicalNotesIgnored"`
	}{settings.CharterRankings, settings.IconRankings, settings.MinRequirements, settings.IdenticalNotesIgnored})

	return string(data)
}

// latestSettings is settings with each source's page capped at latestChartsPerSource.
func latestSettings(settings *model.Settings) *model.Settings {
	capped := *settings
	capped.AutoPaginateThreshold = latestChartsPerSource

	return &capped
}

// newestFirst reorders a finalized response newest first: a feed of new charts is read by date, not by
// the match and priority order searches use.
func newestFirst(response *model.SearchResponse) *model.SearchResponse {
	slices.SortStableFunc(response.Results, func(a model.SearchResult, b model.SearchResult) int {
		return cmp.Compare(b.SortValue, a.SortValue)
	})

	return response
}

// readLatestCache reads a saved first page. A missing or unreadable cache is just a cold start, as is one
// with a result nothing could download, without listings.
func readLatestCache(path string) *latestCharts {
	if path == "" {
		return nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var cached latestCharts
	unlisted := func(result model.SearchResult) bool { return len(result.Listings) == 0 }
	if err = json.Unmarshal(data, &cached); err != nil || len(cached.Results) == 0 || slices.ContainsFunc(cached.Results, unlisted) {
		return nil
	}

	return &cached
}

// writeLatestCache saves a first page; writeFileAtomic means a crash never leaves a torn cache.
func writeLatestCache(path string, latest *latestCharts) error {
	if path == "" {
		return nil
	}

	data, err := json.Marshal(latest)
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}

	return writeFileAtomic(path, data)
}
