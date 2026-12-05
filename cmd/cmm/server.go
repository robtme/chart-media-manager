package main

import (
	"context"

	"github.com/robtme/chart-media-manager/pkg/model"
)

// CreateServer adds a new remote server connection.
func (a *App) CreateServer(ctx context.Context, server *model.Server) error {
	return a.logic.CreateServer(ctx, server)
}

// DeleteServer removes a remote server connection.
func (a *App) DeleteServer(ctx context.Context, id string) error {
	return a.logic.DeleteServer(ctx, id)
}

// FindServers returns all configured remote servers.
func (a *App) FindServers(ctx context.Context) ([]*model.Server, error) {
	return a.logic.FindServers(ctx)
}

// SyncServerLibraries refreshes a server's libraries, giving each a library row here.
func (a *App) SyncServerLibraries(ctx context.Context, serverID string) error {
	return a.logic.SyncServerLibraries(ctx, serverID)
}

// TestServerConnection checks that a server is reachable with the given admin token.
func (a *App) TestServerConnection(ctx context.Context, url string, token string) error {
	return a.logic.TestServerConnection(ctx, url, token)
}
