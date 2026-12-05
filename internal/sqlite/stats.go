package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// FindSongStats counts archived songs and each library's active songs. Library counts and catalogs
// are left for the caller.
func (r *ReadTX) FindSongStats(ctx context.Context) (*model.DashboardStats, error) {
	stats := &model.DashboardStats{SongsByLibrary: make(map[string]int)}

	if err := r.QueryRow(ctx, `SELECT COUNT(*) FROM songs WHERE archived = 1`).Scan(&stats.ArchivedSongs); err != nil {
		return nil, fmt.Errorf("count archived songs: %w", err)
	}

	if err := r.Find(ctx, `SELECT libraryID, COUNT(*) FROM songs WHERE archived = 0 GROUP BY libraryID`, nil, func(rows *sql.Rows) error {
		var count int
		var libraryID string
		if err := rows.Scan(&libraryID, &count); err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		stats.SongsByLibrary[libraryID] = count

		return nil
	}); err != nil {
		return nil, fmt.Errorf("count songs by library: %w", err)
	}

	return stats, nil
}
