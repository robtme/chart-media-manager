package main

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// ExportSettings exports the app settings to a JSON file the user picks and returns its path, or an
// empty string when the user cancels.
func (a *App) ExportSettings(ctx context.Context) (string, error) {
	path, err := a.saveJSONPath("Export Settings", "settings.json")
	if err != nil || path == "" {
		return "", err
	}

	return path, a.logic.ExportSettings(ctx, path)
}

// GetSettings gets the app settings.
func (a *App) GetSettings(ctx context.Context) (*model.Settings, error) {
	return a.logic.GetSettings(ctx)
}

// ImportSettings imports the app settings from a JSON file the user picks and returns its path, or an
// empty string when the user cancels.
func (a *App) ImportSettings(ctx context.Context) (string, error) {
	path, err := a.openJSONPath("Import Settings")
	if err != nil || path == "" {
		return "", err
	}

	return path, a.logic.ImportSettings(ctx, path)
}

// ResetDatabase resets the application database, stopping the sharing servers of the libraries it
// forgets.
func (a *App) ResetDatabase() error {
	if err := a.logic.ResetDatabase(); err != nil {
		return err
	}

	a.shutdownSharing()

	return nil
}

// ResetSettings puts the settings back to their defaults.
func (a *App) ResetSettings(ctx context.Context) error {
	return a.logic.ResetSettings(ctx)
}

// UpdateSettings updates the app settings.
func (a *App) UpdateSettings(ctx context.Context, settings *model.Settings) error {
	return a.logic.UpdateSettings(ctx, settings)
}
