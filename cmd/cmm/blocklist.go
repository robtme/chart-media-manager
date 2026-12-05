package main

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// DeleteBlocklistEntry lets a blocklisted chart show in searches again: this device's when serverID is
// empty, or the given server's.
func (a *App) DeleteBlocklistEntry(ctx context.Context, serverID string, key string) error {
	return a.logic.DeleteBlocklistEntry(ctx, serverID, key)
}

// FindAllBlocklists returns the charts cleanup archived as broken, here and on each connected server,
// newest first.
func (a *App) FindAllBlocklists(ctx context.Context) (*model.Blocklist, error) {
	return a.logic.FindAllBlocklists(ctx)
}
