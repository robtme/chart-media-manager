package model

// DashboardStats summarizes every library for the dashboard. SongsByLibrary counts each library's active
// songs (a remote or server library counts its whole catalog, downloaded or not) and RecentSongs are the
// newest active songs across every library, newest first.
type DashboardStats struct {
	SongsByLibrary map[string]int `json:"songsByLibrary"`
	RecentSongs    []*Song        `json:"recentSongs"`
	TotalSongs     int            `json:"totalSongs"`
	ArchivedSongs  int            `json:"archivedSongs"`
	TotalLibraries int            `json:"totalLibraries"`
}
