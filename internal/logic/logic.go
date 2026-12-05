// Package logic implements domain.Logic: the app's behaviour over the database, the file system and
// the chart sources.
package logic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/httpclient"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

// shutdownTimeout bounds how long Shutdown waits for background work to stop.
const shutdownTimeout = 30 * time.Second

// _ asserts at compile time that Service implements domain.Logic.
var _ domain.Logic = (*Service)(nil)

// Service implements domain.Logic over the database, the file system and the chart sources.
type Service struct {
	logger zerolog.Logger
	db     domain.Database

	// settings is the current snapshot. It's replaced whole, never mutated, so a reader can keep
	// using the pointer it loaded.
	settings atomic.Pointer[model.Settings]

	logPath string
	version string

	// ctx is cancelled by Shutdown; background work (indexing, downloads) runs under it and is tracked
	// by background so Shutdown can wait for it.
	ctx        context.Context
	cancel     context.CancelFunc
	background sync.WaitGroup

	// hostClient downloads from file hosts (charter, manifest and share-origin links), holding every
	// redirect to the same public https rule as the link itself.
	hostClient *http.Client
	// httpClient serves requests to fixed hosts: the chart sources, the search-lead lookups (Last.fm,
	// Spotify, Deezer) and the Onyx install.
	httpClient *http.Client

	// syncCancels holds each running sync's cancel by library ID, guarded by syncMu.
	syncCancels map[string]context.CancelFunc
	syncMu      sync.Mutex

	// manifestCache holds each remote library's last-fetched catalog keyed by library id, revalidated
	// against the remote's ETag so an unchanged catalog isn't re-downloaded. Guarded by manifestMu.
	manifestCache map[string]cachedManifest
	manifestMu    sync.Mutex

	// serverSongs holds server libraries' active songs (serverID -> libraryID -> songs) so listing one or
	// flagging search duplicates against it doesn't refetch the whole library on every call.
	serverSongs map[string]map[string][]*model.Song
	// serverLibraries holds each connected server's own libraries from its last refresh (serverID ->
	// the library's ID there -> library), so a server library's row carries the server's settings.
	serverLibraries map[string]map[string]*model.Library
	// serverBlocklists holds each connected server's blocklist for searches, refetched after
	// serverBlocklistTTL.
	serverBlocklists map[string]cachedBlocklist
	// serverMu guards the three caches above, so dropping a server or library clears them together.
	serverMu sync.Mutex

	// serverLibSyncMu serializes SyncServerLibraries so concurrent refreshes can't create duplicate
	// local rows for the same server library (there's no unique DB constraint on serverID+serverLibraryID).
	serverLibSyncMu sync.Mutex

	// catalogs caches each remote/server library's last count so the dashboard answers at once;
	// catalogRecounts holds in-flight recounts, closed when done. Guarded by catalogMu.
	catalogs        map[string]catalogSummary
	catalogRecounts map[string]chan struct{}
	catalogMu       sync.Mutex

	// searchCache holds sources' recent search responses by request; see searchCached. Guarded by
	// searchCacheMu.
	searchCache   map[string]cachedResponse
	searchCacheMu sync.Mutex

	// downloadJobs and downloadWorkers (running workers) are guarded by downloadMu.
	downloadJobs    []*model.DownloadJob
	downloadWorkers int
	downloadMu      sync.RWMutex

	// onDownloads is the OnDownloadsChanged listener.
	onDownloads atomic.Pointer[func()]

	// deliverMu serializes moving ingested songs into libraries; see moveIntoLibrary.
	deliverMu sync.Mutex

	// failedOrigins holds the failedOriginKey of each hosted-manifest song whose origin turned out to be
	// a pack this session. With no share to fall back to, every sync would download the pack again.
	failedOrigins sync.Map

	// indexLocks holds a *sync.Mutex per library ID that serializes indexFolder and indexSongs, so a
	// re-index's rewrite of every row can't drop a song indexed while it scanned.
	indexLocks sync.Map

	// latest caches the first page of the newest charts, loaded from latestPath on first use;
	// latestLoaded records that load, and latestMu guards both. latestFetchMu runs fetches one at a time,
	// and latestRefreshing keeps background refreshes to one at a time.
	latest           *latestCharts
	latestPath       string
	latestLoaded     bool
	latestMu         sync.Mutex
	latestFetchMu    sync.Mutex
	latestRefreshing atomic.Bool

	// artDir caches album art thumbnails between runs; "" disables it. artSweep prunes it once per run.
	artDir   string
	artSweep sync.Once

	// onyxState is the managed Onyx install's state and onOnyx hears its changes, both guarded by onyxMu;
	// onyxInstallMu runs installs one at a time.
	onyxState     model.OnyxStatus
	onOnyx        func(model.OnyxStatus)
	onyxMu        sync.Mutex
	onyxInstallMu sync.Mutex
}

// New creates the logic service and applies the stored settings.
func New(logger zerolog.Logger, db domain.Database, logPath string, version string) (*Service, error) {
	ctx, cancel := context.WithCancel(context.Background())

	service := Service{
		ctx:              ctx,
		cancel:           cancel,
		db:               db,
		logger:           logger.With().Str("layer", "logic").Logger(),
		logPath:          logPath,
		syncCancels:      make(map[string]context.CancelFunc),
		manifestCache:    make(map[string]cachedManifest),
		latestPath:       cachePath("latest-charts.json"),
		artDir:           cachePath("art"),
		serverSongs:      make(map[string]map[string][]*model.Song),
		serverLibraries:  make(map[string]map[string]*model.Library),
		serverBlocklists: make(map[string]cachedBlocklist),
		catalogs:         make(map[string]catalogSummary),
		catalogRecounts:  make(map[string]chan struct{}),
		searchCache:      make(map[string]cachedResponse),
		version:          version,

		hostClient: publicHTTPSClient(errOriginRedirect),
		httpClient: httpclient.New(),

		downloadJobs: []*model.DownloadJob{},
	}

	settings, err := service.GetSettings(ctx)
	if err != nil {
		cancel()

		return nil, fmt.Errorf("load settings: %w", err)
	}

	service.applySettings(settings)

	return &service, nil
}

// GetVersion returns the application version.
func (s *Service) GetVersion() string {
	return s.version
}

// ResetDatabase wipes the database and every in-memory copy of its contents, so nothing deleted
// (libraries, share tokens, settings) keeps resolving from a cache.
func (s *Service) ResetDatabase() error {
	if err := s.db.Reset(); err != nil {
		return fmt.Errorf("reset database: %w", err)
	}

	// Default archives are only reachable through their library's row, which the reset just deleted.
	if configDir, err := ConfigDir(); err == nil {
		if err = os.RemoveAll(filepath.Join(configDir, defaultArchiveDir)); err != nil {
			s.logger.Warn().Err(err).Msg("Failed to delete the default archives")
		}
	}

	s.manifestMu.Lock()
	clear(s.manifestCache)
	s.manifestMu.Unlock()

	s.serverMu.Lock()
	clear(s.serverSongs)
	clear(s.serverBlocklists)
	clear(s.serverLibraries)
	s.serverMu.Unlock()

	s.catalogMu.Lock()
	clear(s.catalogs)
	s.catalogMu.Unlock()

	// Running jobs finish on their own.
	s.downloadMu.Lock()
	s.downloadJobs = slices.DeleteFunc(s.downloadJobs, func(job *model.DownloadJob) bool {
		return job.Status != model.DownloadStatusInProgress
	})
	s.downloadMu.Unlock()
	s.downloadsChanged()

	settings := model.DefaultSettings()
	s.applySettings(&settings)

	return nil
}

// Shutdown cancels background work (indexing, downloads) and waits for it to stop.
func (s *Service) Shutdown() error {
	s.cancel()

	done := make(chan struct{})

	go func() {
		s.background.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-time.After(shutdownTimeout):
		return errors.New("timed out waiting for background work to stop")
	}
}

// forgetLibrary drops everything cached about a library that's gone or stopped being a server's. The
// forget methods are the only way caches are dropped, so no deletion or write forgets one of them.
func (s *Service) forgetLibrary(library *model.Library) {
	s.manifestMu.Lock()
	delete(s.manifestCache, library.ID)
	s.manifestMu.Unlock()

	s.catalogMu.Lock()
	delete(s.catalogs, library.ID)
	s.catalogMu.Unlock()

	s.serverMu.Lock()
	delete(s.serverSongs[library.ServerID], library.ID)
	delete(s.serverLibraries[library.ServerID], library.ServerLibraryID)
	s.serverMu.Unlock()
}

// forgetServer drops everything cached about a disconnected server.
func (s *Service) forgetServer(serverID string) {
	s.forgetServerSongs(serverID)

	s.serverMu.Lock()
	delete(s.serverLibraries, serverID)
	s.serverMu.Unlock()
}

// forgetServerSongs drops a server's cached song sets and blocklist, so the next search against it
// reflects songs just added, edited, removed, cleaned up or restored.
func (s *Service) forgetServerSongs(serverID string) {
	s.serverMu.Lock()
	delete(s.serverSongs, serverID)
	delete(s.serverBlocklists, serverID)
	s.serverMu.Unlock()
}
