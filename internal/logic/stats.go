package logic

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

const (
	// catalogTimeout bounds fetching remote and server catalogs, so an unreachable one can't stall the
	// dashboard; its library then counts only what's downloaded.
	catalogTimeout = 5 * time.Second
	// recentSongsLimit is how many recently added songs the dashboard lists.
	recentSongsLimit = 8
	// recountWait is how long the dashboard waits on a counted catalog's recount, so songs added since
	// the last load show at once; a slower recount answers with the last count and finishes behind.
	recountWait = 1500 * time.Millisecond
)

// catalogSummary is a remote or server library's catalog as the dashboard shows it: its active song count
// and its newest songs not downloaded here, which the local recent songs can't include.
type catalogSummary struct {
	recent []*model.Song
	size   int
}

// GetDashboardStats counts songs and libraries across the app. Remote and server libraries count their
// whole catalog, not just what's downloaded, and their newest songs join the recent ones.
func (s *Service) GetDashboardStats(ctx context.Context) (*model.DashboardStats, error) {
	var libraries []*model.Library
	var stats *model.DashboardStats

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		if stats, err = tx.FindSongStats(ctx); err != nil {
			return err
		}

		if stats.RecentSongs, err = tx.FindRecentSongs(ctx, recentSongsLimit); err != nil {
			return err
		}

		libraries, err = tx.FindLibraries(ctx, nil)

		return err
	}); err != nil {
		return nil, fmt.Errorf("get dashboard stats: %w", err)
	}

	for _, song := range stats.RecentSongs {
		song.Downloaded = true
	}

	catalogCtx, cancel := context.WithTimeout(ctx, catalogTimeout)
	defer cancel()

	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, lib := range libraries {
		stats.TotalLibraries++

		// Only a library with a source has a catalog to count.
		if !lib.WithCapabilities().Capabilities.Sync {
			continue
		}

		// A counted catalog answers at once, so an unreachable remote only stalls the first load.
		s.catalogMu.Lock()
		summary, counted := s.catalogs[lib.ID]
		s.catalogMu.Unlock()

		if counted {
			recounted := s.recountCatalog(lib)

			wg.Go(func() {
				select {
				case <-recounted:
					s.catalogMu.Lock()
					summary = s.catalogs[lib.ID]
					s.catalogMu.Unlock()
				case <-time.After(recountWait):
				case <-ctx.Done():
				}

				// Other libraries' goroutines write the stats too.
				mu.Lock()
				stats.SongsByLibrary[lib.ID] = summary.size
				stats.RecentSongs = append(stats.RecentSongs, summary.recent...)
				mu.Unlock()
			})

			continue
		}

		wg.Go(func() {
			summary, err := s.countCatalog(catalogCtx, lib)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				// Remember the downloaded count, so later loads answer at once while recounts retry in
				// the background, rather than each waiting out catalogTimeout again. A cancelled call
				// proves nothing about the catalog, so it remembers nothing.
				if ctx.Err() == nil {
					s.catalogMu.Lock()
					s.catalogs[lib.ID] = catalogSummary{size: stats.SongsByLibrary[lib.ID]}
					s.catalogMu.Unlock()
				}

				return
			}

			stats.SongsByLibrary[lib.ID] = summary.size
			stats.RecentSongs = append(stats.RecentSongs, summary.recent...)
		})
	}

	wg.Wait()

	stats.RecentSongs = newestSongs(stats.RecentSongs)

	for _, count := range stats.SongsByLibrary {
		stats.TotalSongs += count
	}

	return stats, nil
}

// countCatalog summarizes a library's catalog and remembers it for later dashboard loads.
func (s *Service) countCatalog(ctx context.Context, lib *model.Library) (catalogSummary, error) {
	summary, err := s.summarizeCatalog(ctx, lib)
	if err != nil {
		s.logger.Debug().Err(err).Str("libraryID", lib.ID).Msg("Catalog unavailable; counting downloaded songs only")

		return catalogSummary{}, err
	}

	s.catalogMu.Lock()
	s.catalogs[lib.ID] = summary
	s.catalogMu.Unlock()

	return summary, nil
}

// newestSongs sorts songs newest first and keeps the dashboard's share of them.
func newestSongs(songs []*model.Song) []*model.Song {
	slices.SortFunc(songs, func(a *model.Song, b *model.Song) int { return b.AddedAt.Compare(a.AddedAt) })

	return songs[:min(len(songs), recentSongsLimit)]
}

// recountCatalog refreshes a remembered catalog count in the background, one recount per library. The
// returned channel closes when the recount (this one, or one already running) is done.
func (s *Service) recountCatalog(lib *model.Library) <-chan struct{} {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()

	if done, busy := s.catalogRecounts[lib.ID]; busy {
		return done
	}

	done := make(chan struct{})
	s.catalogRecounts[lib.ID] = done

	s.background.Go(func() {
		defer func() {
			s.catalogMu.Lock()
			delete(s.catalogRecounts, lib.ID)
			s.catalogMu.Unlock()
			close(done)
		}()

		ctx, cancel := context.WithTimeout(s.ctx, catalogTimeout)
		defer cancel()

		// A failed recount keeps the last count; countCatalog has logged it.
		_, _ = s.countCatalog(ctx, lib)
	})

	return done
}

// summarizeCatalog counts a remote or server library's active songs, downloaded or not, and picks its
// newest undownloaded ones. Remote manifests revalidate by ETag; server songs are fetched fresh, so songs
// added on the server from elsewhere show up. An unreachable source fails the count rather than counting
// only the downloaded songs, which would be cached as the catalog.
func (s *Service) summarizeCatalog(ctx context.Context, lib *model.Library) (catalogSummary, error) {
	b, err := s.backendOf(lib)
	if err != nil {
		return catalogSummary{}, err
	}

	catalog, err := b.catalog(ctx)
	if err != nil {
		return catalogSummary{}, err
	}

	local, err := s.songRows(ctx, lib.ID, new(false))
	if err != nil {
		return catalogSummary{}, err
	}

	songs := mergeCatalog(local, catalog)

	summary := catalogSummary{size: len(songs)}
	pending := make([]*model.Song, 0, len(songs))

	for _, song := range songs {
		if !song.Downloaded && !song.AddedAt.IsZero() {
			pending = append(pending, song)
		}
	}

	// Catalog songs may be shared with the manifest and search caches, so the recent ones are copies
	// filed under this library, as the dashboard links them.
	for _, song := range newestSongs(pending) {
		recent := *song
		recent.LibraryID = lib.ID
		summary.recent = append(summary.recent, &recent)
	}

	return summary, nil
}
