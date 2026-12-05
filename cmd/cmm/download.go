package main

import "github.com/robtme/chart-media-manager/pkg/model"

// ClearDownloadQueue removes finished jobs from the download queue.
func (a *App) ClearDownloadQueue() {
	a.logic.ClearDownloadQueue()
}

// DownloadSong queues a search result for download into a library of any type that takes songs.
func (a *App) DownloadSong(libraryID string, result model.SearchResult) {
	a.logic.DownloadSong(libraryID, result)
}

// FindDownloadQueue returns the download queue.
func (a *App) FindDownloadQueue() []*model.DownloadJob {
	return a.logic.FindDownloadQueue()
}

// RetryDownloads queues finished download jobs again.
func (a *App) RetryDownloads(jobIDs []string) {
	a.logic.RetryDownloads(jobIDs)
}
