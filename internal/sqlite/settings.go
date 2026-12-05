package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// FindSetting returns a setting's stored value, or model.ErrNoResult when it was never saved.
func (r *ReadTX) FindSetting(ctx context.Context, key string) (string, error) {
	var value string

	if err := r.QueryRow(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", model.ErrNoResult
		}

		return "", fmt.Errorf("scan: %w", err)
	}

	return value, nil
}

// UpdateSetting saves a setting's value, inserting it when it was never saved.
func (w *WriteTX) UpdateSetting(ctx context.Context, key string, value string) error {
	_, err := w.Exec(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}
