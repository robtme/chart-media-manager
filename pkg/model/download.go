package model

// DownloadFolder is the folder inside a library that downloaded and imported songs land in.
const DownloadFolder = "Chart Media Manager"

// DownloadStatus is where a download job is in its lifecycle.
type DownloadStatus string

// Download job statuses.
const (
	// DownloadStatusCleanedUp means the song arrived but the library's cleanup rules archived it.
	DownloadStatusCleanedUp  DownloadStatus = "cleaned_up"
	DownloadStatusCompleted  DownloadStatus = "completed"
	DownloadStatusConverting DownloadStatus = "converting"
	DownloadStatusFailed     DownloadStatus = "failed"
	DownloadStatusInProgress DownloadStatus = "in_progress"
	DownloadStatusManual     DownloadStatus = "manual"
	DownloadStatusPending    DownloadStatus = "pending"
)

// DownloadJob is a queued download of one search result.
type DownloadJob struct {
	Result SearchResult   `json:"result"`
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Status DownloadStatus `json:"status"`
	// Active is set when listing the queue: the job is still pending or in progress.
	Active bool `json:"active"`
	// Message says why a job failed, or why cleanup archived its song.
	Message string `json:"message,omitempty"`
	// LibraryID is the library the song goes into, of any type that takes songs.
	LibraryID string `json:"libraryID"`
	Source    Source `json:"source"`
	Size      int64  `json:"size"`
}

// Finished reports whether the job is done, successfully or not.
func (j *DownloadJob) Finished() bool {
	return j.Status != DownloadStatusPending && j.Status != DownloadStatusInProgress &&
		j.Status != DownloadStatusConverting
}
