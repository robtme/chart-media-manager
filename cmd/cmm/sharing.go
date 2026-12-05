package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/robtme/chart-media-manager/internal/http"
)

// GetAvailableIPs gets the available IP addresses.
func (a *App) GetAvailableIPs() []string {
	return http.AvailableIPs()
}

// GetShareURL returns a library's share URL, or "" when it isn't shared or its server isn't running (it
// failed to resume at launch). It never changes state.
func (a *App) GetShareURL(ctx context.Context, libraryID string) (string, error) {
	library, err := a.logic.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return "", err
	}

	if library.Served() {
		a.serversMu.Lock()
		_, running := a.servers[http.ListenAddress(library)]
		a.serversMu.Unlock()

		if !running {
			return "", nil
		}
	}

	servers, err := a.logic.FindServers(ctx)
	if err != nil {
		return "", err
	}

	return http.LibraryShareURL(library, servers), nil
}

// ShareLibrary shares a local library on its saved IP/port and returns its share URL.
func (a *App) ShareLibrary(ctx context.Context, libraryID string) (string, error) {
	library, err := a.logic.SetLibraryShared(ctx, libraryID, true)
	if err != nil {
		return "", err
	}

	if err = a.startServer(http.ListenAddress(library)); err != nil {
		// Roll back so a library is never recorded as shared without a server behind it, even if the
		// call was cancelled meanwhile.
		_, unshareErr := a.logic.SetLibraryShared(context.WithoutCancel(ctx), libraryID, false)

		return "", errors.Join(fmt.Errorf("start sharing server: %w", err), unshareErr)
	}

	return http.ShareURL(library), nil
}

// StopSharing unshares a library, stopping its server once no other shared library uses that address.
func (a *App) StopSharing(ctx context.Context, libraryID string) error {
	library, err := a.logic.SetLibraryShared(ctx, libraryID, false)
	if err != nil {
		return err
	}

	// Unsharing has committed, so a cancel must not leave its server running.
	return a.releaseServer(context.WithoutCancel(ctx), http.ListenAddress(library))
}

// releaseServer stops the server on address unless a shared library still uses it.
func (a *App) releaseServer(ctx context.Context, address string) error {
	libraries, err := a.logic.FindLibraries(ctx)
	if err != nil {
		return err
	}

	for _, lib := range libraries {
		if lib.Served() && http.ListenAddress(lib) == address {
			return nil
		}
	}

	return a.stopServer(address)
}

// resumeSharing starts a server for every address a shared library was saved with.
func (a *App) resumeSharing(ctx context.Context) {
	libraries, err := a.logic.FindLibraries(ctx)
	if err != nil {
		a.logger.Error().Err(err).Msg("Failed to find libraries to resume sharing")

		return
	}

	for _, lib := range libraries {
		if !lib.Served() {
			continue
		}

		if err = a.startServer(http.ListenAddress(lib)); err != nil {
			a.logger.Error().Err(err).Str("libraryID", lib.ID).Msg("Failed to resume sharing library")
		}
	}
}

// shutdownSharing stops every sharing server.
func (a *App) shutdownSharing() {
	a.serversMu.Lock()
	addresses := slices.Collect(maps.Keys(a.servers))
	a.serversMu.Unlock()

	for _, address := range addresses {
		if err := a.stopServer(address); err != nil {
			a.logger.Error().Err(err).Str("address", address).Msg("Failed to stop sharing server")
		}
	}
}

// startServer binds a sharing server on address unless one is already running there. Binding happens
// before returning, so a port in use is reported instead of handing out a URL nothing listens on.
func (a *App) startServer(address string) error {
	a.serversMu.Lock()
	defer a.serversMu.Unlock()

	if _, ok := a.servers[address]; ok {
		return nil
	}

	// Per-library tokens only; the server-level admin API is the headless `serve` command's role.
	server := http.New(a.logger, a.logic, "")
	server.RestrictTo(address)

	listener, err := server.Listen(a.ctx, address)
	if err != nil {
		return err //nolint:wrapcheck // Listen already names the address.
	}

	a.servers[address] = server

	go func() {
		if err := server.Serve(listener); err != nil {
			a.logger.Error().Err(err).Str("address", address).Msg("Sharing server failed")
		}
	}()

	return nil
}

// stopServer shuts down the sharing server on address, if one is running.
func (a *App) stopServer(address string) error {
	a.serversMu.Lock()
	server, ok := a.servers[address]
	delete(a.servers, address)
	a.serversMu.Unlock()

	if !ok {
		return nil
	}

	const shutdownTimeout = 5 * time.Second

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		// Shutdown timed out on a stuck request; closing frees the port.
		_ = server.Close()

		return fmt.Errorf("shutdown sharing server: %w", err)
	}

	return nil
}
