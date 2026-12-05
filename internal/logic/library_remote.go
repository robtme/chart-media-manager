package logic

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/robtme/chart-media-manager/internal/http/client"
	"github.com/robtme/chart-media-manager/pkg/chorus"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// md5Pattern matches the MD5 hash of a chart download.
var md5Pattern = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// cachedManifest is a remote library's last-fetched catalog plus the ETag it was served with, so an
// unchanged catalog can be reused instead of re-downloaded.
type cachedManifest struct {
	etag  string
	songs []*model.Song
}

// syncPlan is what a sync does: download, remove the local copies the source no longer offers, replace
// the outdated copies, and fix the copies whose chart differs from the owner's ([local, remote] pairs).
type syncPlan struct {
	download, remove, outdated []*model.Song
	differs                    [][2]*model.Song
}

// CheckRemoteLibrary checks that a remote library is reachable and runs this app's version, or that a
// manifest link serves a manifest.
func (s *Service) CheckRemoteLibrary(ctx context.Context, link string) error {
	if isManifestURL(link) {
		_, _, err := fetchManifestURL(ctx, link, "")

		return err
	}

	remote, err := newRemoteClient(link)
	if err != nil {
		return err
	}

	remoteVersion, err := remote.FindVersion(ctx)
	if err != nil {
		return fmt.Errorf("find server version: %w", err)
	}

	if remoteVersion != s.version {
		return fmt.Errorf("version mismatch: local %s, remote %s", s.version, remoteVersion)
	}

	return nil
}

// DownloadRemoteSong downloads one song from a remote or server library into its folder. It is an
// explicit user action, so it skips the requirements gate SyncLibrary applies.
func (s *Service) DownloadRemoteSong(ctx context.Context, libraryID string, song *model.Song) error {
	library, b, err := s.syncTarget(ctx, libraryID)
	if err != nil {
		return err
	}

	// A running sync plans from the rows it saw, so a song landing meanwhile would be removed or fetched twice.
	s.syncMu.Lock()
	_, syncing := s.syncCancels[libraryID]
	s.syncMu.Unlock()

	if syncing {
		return fmt.Errorf("sync already in progress for library %s", libraryID)
	}

	fetch, err := b.fetcher(ctx)
	if err != nil {
		return err
	}

	if _, err = s.ingest(ctx, library, deliverLocal, nil, []ingestSource{fetch.source(song)}); err != nil {
		return fmt.Errorf("download song: %w", err)
	}

	return nil
}

// StopSync stops a remote library's running sync. The sync unregisters itself once it has unwound,
// so a new one can't start (and later be orphaned) before then.
func (s *Service) StopSync(libraryID string) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	cancel, exists := s.syncCancels[libraryID]
	if !exists {
		return fmt.Errorf("sync for library %s: %w", libraryID, model.ErrNoResult)
	}

	cancel()

	return nil
}

// SyncLibrary mirrors a remote or server library into its folder (see planSync for what counts as
// outdated).
func (s *Service) SyncLibrary(ctx context.Context, libraryID string, force bool, onProgress model.ProgressFunc) error {
	library, b, err := s.syncTarget(ctx, libraryID)
	if err != nil {
		return err
	}

	syncCtx, done, err := s.startSync(ctx, libraryID)
	if err != nil {
		return err
	}
	defer done()

	// Inside the guard: a second sync's re-index would drop rows this one's downloads just wrote.
	if err = s.indexFolder(syncCtx, libraryID); err != nil {
		return fmt.Errorf("index library before sync: %w", err)
	}

	s.logger.Info().Str("libraryID", libraryID).Str("localPath", library.Path).Msg("Syncing library")

	catalog, err := b.catalog(syncCtx)
	if err != nil {
		return err
	}

	fetch, err := b.fetcher(syncCtx)
	if err != nil {
		return err
	}

	localSongs, err := s.songRows(ctx, libraryID, nil)
	if err != nil {
		return err
	}

	plan := s.planSync(catalog, localSongs, s.settings.Load().MinRequirements, fetch.fromOrigin)
	plan.download = slices.DeleteFunc(plan.download, func(song *model.Song) bool {
		_, failed := s.failedOrigins.Load(failedOriginKey(libraryID, song))

		return failed
	})

	if len(plan.remove) > 0 && len(plan.remove) == len(localSongs) && !force {
		return ErrSyncDeleteAll
	}

	for _, pair := range plan.differs {
		if err = syncCtx.Err(); err != nil {
			return fmt.Errorf("sync stopped: %w", err)
		}

		s.matchOwnerChart(syncCtx, library, pair[0], pair[1])
	}

	// An outdated copy is deleted only once its replacement has downloaded, so a failed download keeps it.
	outdated := make(map[string]*model.Song, len(plan.outdated))

	for _, song := range plan.outdated {
		s.logger.Info().Str("song", song.Name).Msg("Replacing local copy missing difficulties its source charts")

		outdated[model.SongKey(song.Artist, song.Name, song.Charter)] = song
	}

	// Removals run before downloads to free space first.
	for _, song := range plan.remove {
		if err = syncCtx.Err(); err != nil {
			return fmt.Errorf("sync stopped: %w", err)
		}

		s.logger.Warn().Str("song", song.Name).Msg("Deleting local song the source no longer offers")

		if err = s.deleteSongRow(ctx, library, song); err != nil {
			s.logger.Error().Err(err).Str("song", song.Name).Msg("Failed to delete removed song")
		}
	}

	// Songs that did download still get organized when others failed.
	downloadErr := s.downloadRemoteSongs(syncCtx, fetch, library, plan.download, outdated, onProgress)

	// New songs land as "Artist - Name"; organizing puts them where the pattern says, as cleanup does.
	if settings := s.settings.Load(); settings.OrganizeAutomatically && len(plan.download) > 0 && syncCtx.Err() == nil {
		if err = s.organizeLibrary(ctx, libraryID, settings.FolderOrganizationPattern); err != nil {
			s.logger.Error().Err(err).Str("libraryID", libraryID).Msg("Failed to automatically organize library after sync")
		}
	}

	return downloadErr
}

// chartsMore reports whether a charts a difficulty b lacks.
func chartsMore(a *model.Song, b *model.Song) bool {
	for inst, diffs := range a.Instruments {
		for _, diff := range diffs {
			if !model.HasDifficulty(b.Instruments[inst], diff) {
				return true
			}
		}
	}

	return false
}

// downloadRemoteSongs ingests songs from the library's remote or server a few at a time, reporting progress as
// each finishes. A failed song is logged and skipped, and counted in the returned error. A downloaded song
// replaces the outdated local copy with its key.
func (s *Service) downloadRemoteSongs(ctx context.Context, fetch songFetcher, library *model.Library, songs []*model.Song, outdated map[string]*model.Song, onProgress model.ProgressFunc) error {
	// Enough parallelism to hide latency without overwhelming the sharing server.
	const maxWorkers = 4

	type syncResult struct {
		err  error
		song *model.Song
	}

	total := len(songs)
	jobs := make(chan *model.Song, total)
	results := make(chan syncResult, total)

	for _, song := range songs {
		jobs <- song
	}

	close(jobs)

	var wg sync.WaitGroup

	for range min(maxWorkers, total) {
		wg.Go(func() {
			for song := range jobs {
				// Once the sync stops, the songs still queued are dropped rather than each failing.
				if ctx.Err() != nil {
					return
				}

				_, err := s.ingest(ctx, library, deliverLocal, nil, []ingestSource{fetch.source(song)})
				results <- syncResult{song: song, err: err}
			}
		})
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	// Draining until the workers finish handles every song that landed, so none keeps its outdated copy
	// beside it after a stop.
	var failed, done int

	for res := range results {
		done++

		old := outdated[model.SongKey(res.song.Artist, res.song.Name, res.song.Charter)]

		switch {
		case res.err != nil:
			failed++

			// Stopping fails the songs in flight; that's not worth logging.
			if ctx.Err() == nil {
				s.logger.Error().Err(res.err).Str("song", res.song.Name).Msg("Failed to download song during sync")
			}
		case old != nil:
			if err := s.deleteSongRow(context.WithoutCancel(ctx), library, old); err != nil {
				s.logger.Error().Err(err).Str("song", old.Name).Msg("Failed to delete replaced song")
			}
		}

		if onProgress != nil {
			onProgress(done, total, res.song.Name)
		}
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("sync stopped: %w", err)
	}

	if failed > 0 {
		return fmt.Errorf("%d of %d songs could not be downloaded", failed, total)
	}

	return nil
}

// failedOriginKey identifies an origin in a library; a manifest that changes the link or hash gets it
// retried, and every song sharing a failed pack's origin is skipped with it.
func failedOriginKey(libraryID string, song *model.Song) string {
	return libraryID + "|" + song.DownloadURL + "|" + song.DownloadHash
}

// fetchOrigin downloads a shared song into dir from Chorus's mirror, which holds the exact chart the
// owner downloaded, or else from the charter's own host, whose file may have changed since.
func (s *Service) fetchOrigin(ctx context.Context, song *model.Song, dir string) error {
	link := originURL(song)

	if hasMirror(song) {
		err := downloadFromChorus(ctx, s.httpClient, chorus.MirrorURL(song.DownloadHash), dir)
		if err == nil {
			return nil
		}

		// A stopped sync has nothing to fall back for.
		if link == "" || ctx.Err() != nil {
			return fmt.Errorf("download from chorus mirror: %w", err)
		}

		s.logger.Warn().Err(err).Str("song", song.Name).Msg("Chorus's mirror failed; trying the download link")

		if err = clearDir(dir); err != nil {
			return err
		}
	}

	if link == "" {
		return errNoOrigin
	}

	if err := downloadFromHost(ctx, s.hostClient, link, song.Name, dir); err != nil {
		return fmt.Errorf("download from host: %w", err)
	}

	return nil
}

// findManifest fetches a remote library's catalog from its share or manifest link, or nil when it's
// unchanged since etag.
func (s *Service) findManifest(ctx context.Context, link string, etag string) (*model.LibraryManifest, string, error) {
	if isManifestURL(link) {
		return fetchManifestURL(ctx, link, etag)
	}

	remote, err := newRemoteClient(link)
	if err != nil {
		return nil, "", err
	}

	manifest, newETag, err := remote.FindManifest(ctx, etag)
	if err != nil {
		return nil, "", fmt.Errorf("fetch manifest: %w", err)
	}

	return manifest, newETag, nil
}

// handSections returns the difficulty sections a song charts by hand. Regenerating can only reproduce
// another copy's generated sections when both chart the same ones by hand.
func handSections(song *model.Song) map[string]bool {
	sections := make(map[string]bool)

	for inst, diffs := range originInstruments(song, false) {
		for _, diff := range diffs {
			sections[diff+inst] = true
		}
	}

	return sections
}

// hasMirror reports whether Chorus's mirror holds a copy of song. The hash comes from the share, so it
// must be an MD5 rather than a path that could steer the request elsewhere on the mirror's host.
func hasMirror(song *model.Song) bool {
	return song.DownloadSource == model.SourceChorus && md5Pattern.MatchString(song.DownloadHash)
}

// hasOrigin reports whether song can be downloaded from its origin rather than from whoever shares it.
// Songs with none (added by hand, from an unknown source) are still shared as files.
func hasOrigin(song *model.Song) bool {
	return originURL(song) != "" || hasMirror(song)
}

// isNumericLabel reports whether label is all decimal digits or a 0x-prefixed hex number.
func isNumericLabel(label string) bool {
	digits, hex := strings.CutPrefix(label, "0x")
	if label == "" || (hex && digits == "") {
		return false
	}

	for _, r := range digits {
		if (r < '0' || r > '9') && (!hex || r < 'a' || r > 'f') {
			return false
		}
	}

	return true
}

// isPublicHTTPS reports whether link is https on a public host name, so a link someone else wrote can't
// make this client request localhost or its LAN.
func isPublicHTTPS(link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" {
		return false
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")

	// A host of only numeric labels (decimal or 0x hex) is an IP address in disguise.
	if !slices.ContainsFunc(strings.Split(host, "."), func(label string) bool { return !isNumericLabel(label) }) {
		return false
	}

	return net.ParseIP(host) == nil && strings.Contains(host, ".") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost")
}

// matchOwnerChart regenerates a local copy's generated difficulties to match its owner's, then
// re-indexes it. A chart that still differs was edited by its owner (or generated by another version),
// which its origin can't reproduce, so it's left as it is. Only .chart songs have generated sections.
func (s *Service) matchOwnerChart(ctx context.Context, library *model.Library, localCopy *model.Song, owner *model.Song) {
	log := s.logger.With().Str("song", localCopy.Name).Logger()

	dir, err := songAbsDir(library, localCopy)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to find the song's directory")

		return
	}

	if err := matchGenerated(dir, owner.Generated); err != nil {
		log.Warn().Err(err).Msg("Failed to match the owner's generated difficulties")

		return
	}

	if err := s.indexSongs(ctx, library.ID, dir); err != nil {
		log.Warn().Err(err).Msg("Failed to re-index song after matching its owner's chart")
	}

	notesPath, _ := findFold(dir, notesChart)

	if chartHash(notesPath) != owner.ChartHash {
		log.Info().Msg("Chart differs from its owner's in ways its download link can't reproduce; keeping it")
	}
}

// newRemoteClient returns an HTTP client for a remote library's share URL, which carries its token.
func newRemoteClient(link string) (*client.Client, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, fmt.Errorf("invalid library URL: %w", err)
	}

	token := u.Query().Get("token")
	// The path stays: a server behind a reverse proxy can be served under a prefix.
	u.RawQuery, u.Fragment = "", ""

	return client.NewClient(u.String(), token), nil
}

// originSource stages a shared song from its origin (see stageOrigin), or when that fails (a dead link,
// a host's quota), from the share itself through fallback, unless it's nil. The copy keeps the origin's
// keys, so it can be shared on, and takes the owner's metadata and generated difficulties, so the next
// sync matches it.
func (s *Service) originSource(song *model.Song, fallback songFetch) ingestSource {
	return ingestSource{
		name: song.Name,
		stage: func(ctx context.Context, dir string) error {
			err := s.stageOrigin(ctx, song, dir)
			if err == nil || ctx.Err() != nil || fallback == nil {
				return err
			}

			s.logger.Warn().Err(err).Str("song", song.Name).Msg("Origin download failed; downloading from the share")

			if err = clearDir(dir); err != nil {
				return err
			}

			return fetchedSource(song, fallback).stage(ctx, dir)
		},
		finish: func(dir string) error {
			origin := model.SearchResult{Source: song.DownloadSource, MD5: song.DownloadHash, HostURL: song.DownloadURL}
			if err := s.updateMetadataAfterDownload(dir, origin); err != nil {
				return err
			}

			paths, err := findSongINIs(dir)
			if err != nil {
				return err
			}

			// updateMetadataAfterDownload only logs a failed save, which leaves a .mid-only song without one.
			if len(paths) == 0 {
				return errors.New("couldn't write the downloaded song's song.ini")
			}

			if err = updateSongINI(paths[0], song); err != nil {
				return err
			}

			if err = matchGenerated(filepath.Dir(paths[0]), song.Generated); err != nil {
				return fmt.Errorf("match the owner's generated difficulties: %w", err)
			}

			return nil
		},
	}
}

// originURL returns song's download link, or "" when it isn't one this client should fetch. The link
// comes from the share, so only public https hosts are accepted (redirects too): a share
// mustn't make clients request localhost or their LAN. A public name resolving to a private address still
// gets through; blocking that needs a dialer check.
func originURL(song *model.Song) string {
	if !isPublicHTTPS(song.DownloadURL) {
		return ""
	}

	return song.DownloadURL
}

// planSync matches the catalog to local copies by model.SongKey. A copy is outdated only when the source
// charts more, or copies generated here would be replaced every sync. With fromOrigin, a copy from the
// owner's own download can't gain anything by re-downloading, so only its generated sections are matched
// (differs). Songs failing local requirements aren't downloaded but still count as offered, so their
// copies are kept.
func (s *Service) planSync(remoteSongs []*model.Song, localSongs []*model.Song, requirements []model.InstrumentRequirement, fromOrigin bool) syncPlan {
	local := make(map[string]*model.Song, len(localSongs))
	for _, song := range localSongs {
		local[model.SongKey(song.Artist, song.Name, song.Charter)] = song
	}

	remote := make(map[string]bool, len(remoteSongs))

	var plan syncPlan

	for _, song := range remoteSongs {
		key := model.SongKey(song.Artist, song.Name, song.Charter)
		remote[key] = true

		if localCopy, ok := local[key]; ok {
			switch {
			case fromOrigin && hasOrigin(song) && sameOrigin(song, localCopy):
				// Generated sections are all matchOwnerChart can fix; trying anything else would rewrite and
				// re-index the song every sync.
				if song.ChartHash != "" && song.ChartHash != localCopy.ChartHash && !slices.Equal(song.Generated, localCopy.Generated) &&
					maps.Equal(handSections(song), handSections(localCopy)) {
					plan.differs = append(plan.differs, [2]*model.Song{localCopy, song})
				}
			case chartsMore(song, localCopy):
				plan.outdated = append(plan.outdated, localCopy)
				plan.download = append(plan.download, song)
			}

			continue
		}

		if ok, reason := meetsRequirements(song, requirements); !ok {
			s.logger.Debug().Str("song", song.Name).Str("reason", reason).Msg("Skipping remote song that fails local requirements")

			continue
		}

		plan.download = append(plan.download, song)
	}

	for _, song := range localSongs {
		if !remote[model.SongKey(song.Artist, song.Name, song.Charter)] {
			plan.remove = append(plan.remove, song)
		}
	}

	return plan
}

// refusePack returns errOriginPack when dir holds more than one song: a pack would deliver songs the
// owner doesn't share, which the next sync then deletes.
func refusePack(dir string) error {
	paths, err := findSongINIs(dir)
	if err != nil {
		return err
	}

	if len(paths) > 1 {
		return errOriginPack
	}

	return nil
}

// remoteArt fetches a song's art from the library's remote, so the catalog can show art for songs that
// aren't on this device yet. A manifest link has no one to ask.
func (s *Service) remoteArt(ctx context.Context, library *model.Library, songID string) (string, error) {
	if isManifestURL(library.URL) {
		return "", nil
	}

	return s.cachedArt("remote:"+library.URL+":"+songID, remoteArtTTL, func() (string, error) {
		remote, err := newRemoteClient(library.URL)
		if err != nil {
			return "", err
		}

		art, err := remote.FindSharedSongArt(ctx, songID)
		if err != nil {
			return "", fmt.Errorf("find remote song art: %w", err)
		}

		return art, nil
	})
}

// remoteManifestSongs returns the library's remote catalog, revalidating the cached copy by ETag so an
// unchanged catalog isn't downloaded again. Songs are marked not-downloaded before they're cached, so
// callers can share the slice without writing to it. A manifest link lists only songs with an origin,
// as there's no share to download the rest from.
func (s *Service) remoteManifestSongs(ctx context.Context, library *model.Library) ([]*model.Song, error) {
	cached, _ := s.manifestCache.Get(library.ID)

	manifest, etag, err := s.findManifest(ctx, library.URL, cached.etag)
	if err != nil {
		return nil, err
	}

	if manifest == nil {
		return cached.songs, nil
	}

	manifest.Songs = slices.DeleteFunc(manifest.Songs, func(song *model.Song) bool { return song == nil })

	if isManifestURL(library.URL) {
		manifest.Songs = slices.DeleteFunc(manifest.Songs, func(song *model.Song) bool { return !hasOrigin(song) })
	}

	for _, song := range manifest.Songs {
		song.Directory = ""
		song.Downloaded = false
	}

	s.manifestCache.Set(library.ID, cachedManifest{etag: etag, songs: manifest.Songs})

	return manifest.Songs, nil
}

// sameOrigin reports whether two copies of a song came from the same download.
func sameOrigin(a *model.Song, b *model.Song) bool {
	return a.DownloadURL == b.DownloadURL && a.DownloadHash == b.DownloadHash
}

// stageOrigin fetches song from its origin and converts it, refusing a pack so the caller can fall back
// when it has a share.
func (s *Service) stageOrigin(ctx context.Context, song *model.Song, dir string) error {
	if err := s.fetchOrigin(ctx, song, dir); err != nil {
		return err
	}

	if err := s.convertPackage(ctx, dir, nil); err != nil {
		return err
	}

	return refusePack(dir)
}

// startSync registers a cancelable sync for the library, refusing a second concurrent one. done
// cancels and unregisters it.
func (s *Service) startSync(ctx context.Context, libraryID string) (context.Context, func(), error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()

	if _, exists := s.syncCancels[libraryID]; exists {
		return nil, nil, fmt.Errorf("sync already in progress for library %s", libraryID)
	}

	syncCtx, cancel := context.WithCancel(ctx)
	s.syncCancels[libraryID] = cancel

	return syncCtx, func() {
		cancel()
		s.syncMu.Lock()
		delete(s.syncCancels, libraryID)
		s.syncMu.Unlock()
	}, nil
}

// syncTarget loads a library that songs can be downloaded into from its source, with its backend.
func (s *Service) syncTarget(ctx context.Context, libraryID string) (*model.Library, libraryBackend, error) { //nolint:ireturn // As for backend.
	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return nil, nil, err
	}

	if !library.Capabilities.Sync {
		return nil, nil, model.ErrLibraryUnsupported
	}

	if library.Path == "" {
		return nil, nil, errors.New("set a folder for this library to download into")
	}

	b, err := s.backendOf(library)
	if err != nil {
		return nil, nil, err
	}

	return library, b, nil
}
