package logic

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

const (
	// serverBlocklistTimeout bounds fetching a server's blocklist, so an unreachable server can't stall
	// searches; serverBlocklistTTL is how long a fetched one (or a failed fetch) is reused.
	serverBlocklistTimeout = 3 * time.Second
	serverBlocklistTTL     = time.Minute
)

// cachedBlocklist is a connected server's blocklist as searches last saw it.
type cachedBlocklist struct {
	entries []*model.BlocklistEntry
	fetched time.Time
}

// DeleteBlocklistEntry lets a chart show in searches again: one this device blocklisted when serverID is
// empty, or one the given server did.
func (s *Service) DeleteBlocklistEntry(ctx context.Context, serverID string, key string) error {
	if serverID != "" {
		c, err := s.adminClient(ctx, serverID)
		if err != nil {
			return err
		}

		if err = c.DeleteAdminBlocklistEntry(ctx, key); err != nil {
			return fmt.Errorf("delete server blocklist entry: %w", err)
		}

		s.forgetServerSongs(serverID)

		return nil
	}

	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.DeleteBlocklistEntry(ctx, key)
	}); err != nil {
		return fmt.Errorf("delete blocklist entry: %w", err)
	}

	return nil
}

// FindAllBlocklists returns this device's blocklist and each connected server's, newest first. A server
// that can't be reached is named in Unavailable rather than failing the listing.
func (s *Service) FindAllBlocklists(ctx context.Context) (*model.Blocklist, error) {
	entries, err := s.FindBlocklist(ctx)
	if err != nil {
		return nil, err
	}

	servers, err := s.FindServers(ctx)
	if err != nil {
		return nil, err
	}

	blocklist := &model.Blocklist{Entries: entries}

	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, server := range servers {
		wg.Go(func() {
			// Bounded as for searches, so one hung server doesn't hold up the whole listing.
			fetchCtx, cancel := context.WithTimeout(ctx, serverBlocklistTimeout)
			defer cancel()

			serverEntries, err := s.serverBlocklist(fetchCtx, server.ID)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				s.logger.Warn().Err(err).Str("serverID", server.ID).Msg("Couldn't load server blocklist")
				blocklist.Unavailable = append(blocklist.Unavailable, server.Name)

				return
			}

			for _, entry := range serverEntries {
				entry.ServerID = server.ID
			}

			blocklist.Entries = append(blocklist.Entries, serverEntries...)
		})
	}

	wg.Wait()

	slices.SortFunc(blocklist.Entries, func(a *model.BlocklistEntry, b *model.BlocklistEntry) int { return b.CreatedAt.Compare(a.CreatedAt) })

	return blocklist, nil
}

// FindBlocklist returns the charts cleanup on this device archived as broken, newest first.
func (s *Service) FindBlocklist(ctx context.Context) ([]*model.BlocklistEntry, error) {
	var entries []*model.BlocklistEntry

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		entries, err = tx.FindBlocklist(ctx)

		return err
	}); err != nil {
		return nil, fmt.Errorf("find blocklist: %w", err)
	}

	return entries, nil
}

// cachedServerBlocklist returns a server's blocklist, fetched at most once per serverBlocklistTTL. A failed
// fetch is cached as empty too, so an unreachable server only delays one search per TTL.
func (s *Service) cachedServerBlocklist(ctx context.Context, serverID string) []*model.BlocklistEntry {
	s.serverMu.Lock()
	cached, ok := s.serverBlocklists[serverID]
	s.serverMu.Unlock()

	if ok && time.Since(cached.fetched) < serverBlocklistTTL {
		return cached.entries
	}

	fetchCtx, cancel := context.WithTimeout(ctx, serverBlocklistTimeout)
	defer cancel()

	entries, err := s.serverBlocklist(fetchCtx, serverID)
	if err != nil {
		// Only the server's failure is remembered; a cancelled search mustn't unhide its charts for a TTL.
		if ctx.Err() != nil {
			return nil
		}

		s.logger.Debug().Err(err).Str("serverID", serverID).Msg("Server blocklist unavailable; its blocked charts won't be hidden")
	}

	s.serverMu.Lock()
	s.serverBlocklists[serverID] = cachedBlocklist{fetched: time.Now(), entries: entries}
	s.serverMu.Unlock()

	return entries
}

// markBlocked sets each result's Blocked reason from this instance's blocklist and every connected
// server's. A failed lookup only logs: the results are still worth showing unmarked.
func (s *Service) markBlocked(ctx context.Context, results []model.SearchResult) {
	// A cancelled search's response is dropped, so there's nothing to mark or warn about.
	if ctx.Err() != nil {
		return
	}

	entries, err := s.FindBlocklist(ctx)
	if err != nil {
		// Cancelled mid-lookup is no failure either.
		if ctx.Err() != nil {
			return
		}

		s.logger.Warn().Err(err).Msg("Failed to load blocklist; blocked charts won't be hidden")
	}

	servers, err := s.FindServers(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}

		s.logger.Warn().Err(err).Msg("Failed to load servers; their blocked charts won't be hidden")
	}

	// Sequential: each fetch is cached per TTL and timed out, and users have one or two servers.
	for _, server := range servers {
		entries = append(entries, s.cachedServerBlocklist(ctx, server.ID)...)
	}

	if len(entries) == 0 {
		return
	}

	// Keyed afresh from the entry's fields: a stored key written under an older normalization would miss.
	reasons := make(map[string]string, len(entries))
	for _, entry := range entries {
		reasons[model.SongKey(entry.Artist, entry.Name, entry.Charter)] = entry.Reason
	}

	// Only a listed chart is marked, so a reason the source's own data gave (Chorus's identical notes)
	// stands.
	for i, res := range results {
		if reason, ok := reasons[model.SongKey(res.Artist, res.Title, res.Charter)]; ok {
			results[i].Blocked = reason
		}
	}
}

// newBlocklistEntry records a song cleanup archived for broken difficulties.
func newBlocklistEntry(song *model.Song) *model.BlocklistEntry {
	return &model.BlocklistEntry{
		CreatedAt: time.Now(),
		Key:       model.SongKey(song.Artist, song.Name, song.Charter),
		Artist:    song.Artist,
		Name:      song.Name,
		Charter:   song.Charter,
		Reason:    strings.TrimPrefix(song.MoveReason, invalidDifficultyReason),
	}
}

// serverBlocklist returns the charts cleanup on the given server archived as broken.
func (s *Service) serverBlocklist(ctx context.Context, serverID string) ([]*model.BlocklistEntry, error) {
	c, err := s.adminClient(ctx, serverID)
	if err != nil {
		return nil, err
	}

	entries, err := c.FindAdminBlocklist(ctx)
	if err != nil {
		return nil, fmt.Errorf("find server blocklist: %w", err)
	}

	return entries, nil
}
