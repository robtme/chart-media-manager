package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/litex"
)

// CreateBlocklistEntry records a broken chart, replacing the reason when it's already listed.
func (w *WriteTX) CreateBlocklistEntry(ctx context.Context, entry *model.BlocklistEntry) error {
	if _, err := w.Exec(ctx, `INSERT INTO blocklist (key, artist, name, charter, reason, createdAt) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET reason = excluded.reason`,
		entry.Key, entry.Artist, entry.Name, entry.Charter, entry.Reason, unixOrZero(entry.CreatedAt)); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// DeleteBlocklistEntry removes a chart from the blocklist. Removing one that isn't listed is a no-op, so
// restoring a song needn't check first.
func (w *WriteTX) DeleteBlocklistEntry(ctx context.Context, key string) error {
	if _, err := w.Exec(ctx, `DELETE FROM blocklist WHERE key = ?`, key); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// FindBlocklist returns every blocklisted chart, newest first.
func (r *ReadTX) FindBlocklist(ctx context.Context) ([]*model.BlocklistEntry, error) {
	stmt, args, err := litex.BuildQuery("blocklist", "key", "key, artist, name, charter, reason, createdAt", &litex.Filter{OrderBy: "createdAt"},
		func(where []string, args []any) ([]string, []any) { return where, args })
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}

	entries := make([]*model.BlocklistEntry, 0)

	if err = r.Find(ctx, stmt, args, func(rows *sql.Rows) error {
		var createdAt int64
		var entry model.BlocklistEntry

		if err := rows.Scan(&entry.Key, &entry.Artist, &entry.Name, &entry.Charter, &entry.Reason, &createdAt); err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		entry.CreatedAt = timeOrZero(createdAt)
		entries = append(entries, &entry)

		return nil
	}); err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}

	return entries, nil
}
