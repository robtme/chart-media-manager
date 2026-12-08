package main

import "github.com/robtme/chart-media-manager/pkg/model"

// ClearDownloadQueue removes finished jobs from the download queue.
func (a *App) ClearDownloadQueue() {
	a.logic.ClearDownloadQueue()
}

// DownloadSongs queues search results for download into a library of any type that takes songs.
func (a *App) DownloadSongs(libraryID string, results []model.SearchResult) {
	a.logic.DownloadSongs(libraryID, results)
}

// FindDownloadQueue returns the download queue.
func (a *App) FindDownloadQueue() []*model.DownloadJob {
	return a.logic.FindDownloadQueue()
}

// RetryDownloads queues finished download jobs again.
func (a *App) RetryDownloads(jobIDs []string) {
	a.logic.RetryDownloads(jobIDs)
}
