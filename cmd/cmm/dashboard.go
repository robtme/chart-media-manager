package main

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// GetDashboardStats gets the dashboard stats.
func (a *App) GetDashboardStats(ctx context.Context) (*model.DashboardStats, error) {
	return a.logic.GetDashboardStats(ctx)
}
