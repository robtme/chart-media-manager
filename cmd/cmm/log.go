package main

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// ClearLogs empties the log file.
func (a *App) ClearLogs() error {
	return a.logic.ClearLogs()
}

// FindLogs finds logs matching the filter.
func (a *App) FindLogs(ctx context.Context, filter *model.LogFilter) ([]*model.Log, error) {
	return a.logic.FindLogs(ctx, filter)
}
