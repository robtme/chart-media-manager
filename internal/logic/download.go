package logic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
	"github.com/robtme/chart-media-manager/pkg/model"
	"gopkg.in/ini.v1"
)

const (
	// downloadHashKey is the song.ini key holding the chart's hash on its source (Chorus's MD5, the name
	// of its mirror's copy when downloadURLKey's link has rotted).
	downloadHashKey = "cmm_download_hash"
	// downloadSourceKey is the song.ini key naming the source the chart was downloaded from.
	downloadSourceKey = "cmm_download_source"
	// downloadURLKey is the song.ini key holding the charter's own link to the chart (see Listing.HostURL).
	downloadURLKey = "cmm_download_url"
	// sizeEventInterval spaces a download's size updates, as each one makes the UI reload the queue.
	sizeEventInterval = 500 * time.Millisecond
	// maxFinishedDownloads caps how many completed/failed jobs the queue keeps, so a long-running
	// headless server's queue doesn't grow forever between manual clears.
	maxFinishedDownloads = 200
)

// ClearDownloadQueue removes all completed and failed jobs from the queue.
func (s *Service) ClearDownloadQueue() {
	defer s.downloadsChanged()

	s.downloadMu.Lock()
	defer s.downloadMu.Unlock()

	s.downloadJobs = slices.DeleteFunc(s.downloadJobs, (*model.DownloadJob).Finished)
}

// DownloadSongs queues search results for download into a library as one queue change. A server
// library's songs are downloaded here, then uploaded.
func (s *Service) DownloadSongs(libraryID string, results []model.SearchResult) {
	defer s.downloadsChanged()

	s.downloadMu.Lock()
	defer s.downloadMu.Unlock()

	s.downloadJobs = pruneFinishedDownloads(s.downloadJobs)

	for _, result := range results {
		if len(result.Listings) == 0 {
			continue
		}

		// The job needs the chart alone, not the song's other charts riding along on every queue event.
		result.Others = nil
		s.downloadJobs = append(s.downloadJobs, &model.DownloadJob{
			ID:        uuid.NewV7().String(),
			Name:      fmt.Sprintf("%s - %s", result.Artist, result.Title),
			Status:    model.DownloadStatusPending,
			LibraryID: libraryID,
			Source:    result.Listings[0].Source,
			Result:    result,
		})
	}

	s.startDownloadWorkers()
}

// FindDownloadQueue returns copies of the queued jobs, so callers never race the workers writing them.
func (s *Service) FindDownloadQueue() []*model.DownloadJob {
	s.downloadMu.RLock()
	defer s.downloadMu.RUnlock()

	queue := make([]*model.DownloadJob, len(s.downloadJobs))

	for i, job := range s.downloadJobs {
		jobCopy := *job
		jobCopy.Active = !job.Finished()
		queue[i] = &jobCopy
	}

	return queue
}

// OnDownloadsChanged sets fn to be called whenever the download queue changes, so the UI needn't poll it.
func (s *Service) OnDownloadsChanged(fn func()) {
	s.onDownloads.Store(&fn)
}

// RetryDownloads queues the given finished jobs again.
func (s *Service) RetryDownloads(jobIDs []string) {
	defer s.downloadsChanged()

	s.downloadMu.Lock()
	defer s.downloadMu.Unlock()

	for _, job := range s.downloadJobs {
		if job.Finished() && slices.Contains(jobIDs, job.ID) {
			job.Status, job.Message, job.Result.ManualDownloadURL, job.Size = model.DownloadStatusPending, "", "", 0
		}
	}

	s.startDownloadWorkers()
}

// claimDownload marks the next pending job in progress. When there's none (or the service is
// stopping) the worker retires; that happens under the same lock enqueue takes, so a job queued
// concurrently always finds a worker.
func (s *Service) claimDownload(ctx context.Context) *model.DownloadJob {
	s.downloadMu.Lock()
	defer s.downloadMu.Unlock()

	if ctx.Err() == nil {
		for _, job := range s.downloadJobs {
			if job.Status == model.DownloadStatusPending {
				job.Status = model.DownloadStatusInProgress

				return job
			}
		}
	}

	s.downloadWorkers--

	return nil
}

// downloadsChanged tells the OnDownloadsChanged listener the queue changed. It's called without
// downloadMu held, so the listener may read the queue.
func (s *Service) downloadsChanged() {
	if fn := s.onDownloads.Load(); fn != nil {
		(*fn)()
	}
}

// executeDownload ingests the job's song into its library.
func (s *Service) executeDownload(ctx context.Context, job *model.DownloadJob) (*model.IngestResult, error) {
	b, err := s.backend(ctx, job.LibraryID)
	if err != nil {
		return nil, err
	}

	// delivered is the listing the chart came from, which song.ini records.
	var delivered model.Listing

	return b.ingest(ctx, []ingestSource{{
		name: job.Name,
		stage: func(ctx context.Context, dir string) error {
			listing, err := s.downloadSong(ctx, job, dir)
			delivered = listing

			return err
		},
		converting: func(active bool) {
			s.downloadMu.Lock()
			job.Status = model.DownloadStatusInProgress
			if active {
				job.Status = model.DownloadStatusConverting
			}
			s.downloadMu.Unlock()
			s.downloadsChanged()
		},
		finish: func(dir string) error {
			if err := s.updateMetadataAfterDownload(dir, job.Result, delivered); err != nil {
				return err
			}

			// The download's song.ini may only exist now, which generation records into.
			if s.settings.Load().GenerateDifficulties {
				s.generateStaged(dir)
			}

			return nil
		},
	}}, nil)
}

// downloadSong downloads the job's song into dir from the first of its listings that delivers, and returns that listing.
func (s *Service) downloadSong(ctx context.Context, job *model.DownloadJob, dir string) (model.Listing, error) {
	var errs []error

	for _, listing := range downloadListings(job.Result.Listings) {
		fallback := len(errs) > 0
		if fallback {
			if err := s.resetDownload(job, dir); err != nil {
				return model.Listing{}, err
			}
		}

		if err := s.downloadFrom(ctx, job, &listing, fallback, dir); err != nil {
			// A fallback on a host the user must open by hand isn't the link they picked, so it can't
			// decide that the job needs a manual download.
			if _, manual := errors.AsType[manualDownloadRequiredError](err); !manual || !fallback {
				errs = append(errs, err)
			}

			if ctx.Err() != nil {
				break
			}

			continue
		}

		// The queue shows the source that delivered the chart.
		s.downloadMu.Lock()
		job.Source = listing.Source
		s.downloadMu.Unlock()

		return listing, nil
	}

	return model.Listing{}, fmt.Errorf("download song: %w", errors.Join(errs...))
}

// downloadListings returns the listings to try in order, leaving out one whose link an earlier one tries.
func downloadListings(listings []model.Listing) []model.Listing {
	tried := make(map[string]bool, len(listings))
	order := make([]model.Listing, 0, len(listings))

	for _, listing := range listings {
		if tried[listing.DownloadURL] {
			continue
		}

		order = append(order, listing)
		tried[listing.DownloadURL] = true

		// Only a Chorus listing's public link is tried, as its mirror's fallback.
		if listing.Source == model.SourceChorus && isPublicHTTPS(listing.HostURL) {
			tried[listing.HostURL] = true
		}
	}

	return order
}

// resetDownload clears what a failed attempt left in dir and starts the byte count over.
func (s *Service) resetDownload(job *model.DownloadJob, dir string) error {
	if err := clearDir(dir); err != nil {
		return err
	}

	s.downloadMu.Lock()
	job.Size = 0
	s.downloadMu.Unlock()
	s.downloadsChanged()

	return nil
}

// downloadFrom downloads the job's chart from one of its listings into dir. A fallback listing stands in
// for the one the user picked, so like the charter's link it must deliver that one chart, never a pack.
func (s *Service) downloadFrom(ctx context.Context, job *model.DownloadJob, listing *model.Listing, fallback bool, dir string) error {
	// The last bytes can arrive within sizeEventInterval of the previous update.
	defer s.downloadsChanged()

	var lastEvent time.Time

	count := func(n int64) {
		s.downloadMu.Lock()
		job.Size += n
		notify := time.Since(lastEvent) >= sizeEventInterval
		if notify {
			lastEvent = time.Now()
		}
		s.downloadMu.Unlock()

		if notify {
			s.downloadsChanged()
		}
	}

	chorusClient := httpclient.CountBytes(s.httpClient, count)
	hostClient := httpclient.CountBytes(s.hostClient, count)

	var err error

	switch listing.Source {
	case model.SourceChorus:
		err = downloadFromChorus(ctx, chorusClient, listing.DownloadURL, dir)
		// As downloadOrigin does, a failed mirror falls back to the charter's own copy.
		if err != nil && isPublicHTTPS(listing.HostURL) && ctx.Err() == nil {
			s.logger.Warn().Err(err).Str("song", job.Name).Msg("Chorus download failed; trying the charter's link")

			if err = s.resetDownload(job, dir); err != nil {
				return err
			}

			if err = downloadFromHost(ctx, hostClient, listing.HostURL, job.Result.Title, dir); err == nil {
				err = refusePack(dir)
			}
		}
	case model.SourceRhythmVerse:
		err = downloadFromHost(ctx, hostClient, listing.DownloadURL, job.Result.Title, dir)
		if err == nil && fallback {
			err = refusePack(dir)
		}

		// Onyx converts only a game package's largest file, so a fallback package can't be checked for
		// holding just this chart.
		if err == nil && fallback && !hasChart(dir) {
			err = errors.New("the fallback download is a game package, not a Clone Hero chart")
		}
	default:
		return fmt.Errorf("unknown download source: %s", listing.Source)
	}

	return err
}

// processDownload runs one claimed job and records how it ended.
func (s *Service) processDownload(ctx context.Context, job *model.DownloadJob) {
	result, err := s.executeDownload(ctx, job)

	s.downloadMu.Lock()

	manualErr, manual := errors.AsType[manualDownloadRequiredError](err)

	switch {
	case manual:
		job.Status = model.DownloadStatusManual
		job.Message = "Unsupported host; needs manual download"
		job.Result.ManualDownloadURL = manualErr.url
	case err != nil:
		job.Status = model.DownloadStatusFailed
		job.Message = err.Error()
	case result.Added == 0:
		// The download worked; cleanup archiving the song is the rules doing their job, not a failure.
		job.Status = model.DownloadStatusCleanedUp
		// A lone song shows just its reason; its queue row already names it.
		if len(result.ArchivedReasons) == 1 && len(result.Failed) == 0 {
			job.Message = result.ArchivedReasons[0]
		} else {
			job.Message = strings.Join(result.Archived, "; ")
		}
	default:
		job.Status = model.DownloadStatusCompleted
	}

	s.downloadMu.Unlock()
	s.downloadsChanged()
}

// pruneFinishedDownloads drops the oldest finished jobs beyond maxFinishedDownloads.
func pruneFinishedDownloads(jobs []*model.DownloadJob) []*model.DownloadJob {
	finished := 0

	for _, job := range jobs {
		if job.Finished() {
			finished++
		}
	}

	drop := finished - maxFinishedDownloads

	return slices.DeleteFunc(jobs, func(job *model.DownloadJob) bool {
		if drop > 0 && job.Finished() {
			drop--

			return true
		}

		return false
	})
}

// runDownloads processes pending jobs until none are left or the service shuts down.
func (s *Service) runDownloads(ctx context.Context) {
	for {
		job := s.claimDownload(ctx)
		if job == nil {
			return
		}

		s.downloadsChanged()
		s.processDownload(ctx, job)
	}
}

// startDownloadWorkers tops the pool up to the configured concurrency. Called with downloadMu held
// after queueing a job; workers exit once nothing is pending, so idle the pool costs nothing.
func (s *Service) startDownloadWorkers() {
	limit := max(1, s.settings.Load().MaxDownloadConcurrency)

	for ; s.downloadWorkers < limit; s.downloadWorkers++ {
		s.background.Go(func() { s.runDownloads(s.ctx) })
	}
}

// updateMetadataAfterDownload fills song.ini keys the chart left empty from the search result, and records
// the listing it came from. Packs often nest the song in a folder, so the first song.ini under destDir is
// used. A chart shipped without one gets a new song.ini beside it, since indexing only discovers songs
// through song.ini. A download with neither is an error: nothing in it can be indexed, so it mustn't count
// as completed.
func (s *Service) updateMetadataAfterDownload(destDir string, result model.SearchResult, listing model.Listing) error {
	var chartDir, iniPath string

	_ = filepath.WalkDir(destDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // An unreadable entry just isn't a candidate.
		}

		switch strings.ToLower(d.Name()) {
		case songINI:
			iniPath = path

			return filepath.SkipAll
		case notesChart, notesMid:
			if chartDir == "" {
				chartDir = filepath.Dir(path)
			}
		}

		return nil
	})

	cfg := ini.Empty()

	switch {
	case iniPath != "":
		var err error

		if cfg, err = loadSongINI(iniPath); err != nil {
			return fmt.Errorf("read downloaded song: %w", err)
		}
	case chartDir != "":
		iniPath = filepath.Join(chartDir, songINI)
	default:
		return errors.New("download contains no chart; it may be corrupt or in an unsupported format")
	}

	section := songSection(cfg)
	updated := false

	// Metadata only fills gaps, but where this chart came from is always rewritten: a fresh download
	// knows better than a stale copy. Ordered so added keys land in a stable order.
	for _, field := range []struct {
		name, value string
		overwrite   bool
	}{
		{"artist", result.Artist, false},
		{"name", result.Title, false},
		{"album", result.Album, false},
		{"charter", result.Charter, false},
		{downloadHashKey, listing.MD5, true},
		{downloadSourceKey, string(listing.Source), true},
		{downloadURLKey, listing.HostURL, true},
	} {
		if field.value == "" || !field.overwrite && iniValue(section, field.name) != "" {
			continue
		}

		setINIValue(section, field.name, field.value)
		updated = true
	}

	if updated {
		if err := saveSongINI(cfg, iniPath); err != nil {
			return fmt.Errorf("update downloaded song: %w", err)
		}

		s.logger.Info().Str("path", iniPath).Msg("Updated song.ini with missing metadata")
	}

	return nil
}
