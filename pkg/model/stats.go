package model

// DashboardStats summarizes every library for the dashboard.
type DashboardStats struct {
	// SongsByLibrary counts each library's active songs; a remote or server library counts its whole
	// catalog, downloaded or not.
	SongsByLibrary map[string]int `json:"songsByLibrary"`
	// RecentSongs are the most recently added active songs across every library, newest first.
	RecentSongs    []*Song `json:"recentSongs"`
	TotalSongs     int     `json:"totalSongs"`
	ArchivedSongs  int     `json:"archivedSongs"`
	TotalLibraries int     `json:"totalLibraries"`
}
