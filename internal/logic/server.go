package logic

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/internal/http/client"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// serverLibraryDiff is what SyncServerLibraries must write. Computing it first skips empty write
// transactions.
type serverLibraryDiff struct {
	create, rename, prune []*model.Library
}

// CreateServer persists a new remote server connection.
func (s *Service) CreateServer(ctx context.Context, server *model.Server) error {
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateServer(ctx, server)
	}); err != nil {
		return fmt.Errorf("create server: %w", err)
	}

	return nil
}

// DeleteServer removes a server connection with its libraries' rows. A library synced to a folder
// becomes a local library instead, so its downloaded songs stay usable.
func (s *Service) DeleteServer(ctx context.Context, id string) error {
	// See SyncServerLibraries.
	s.serverLibSyncMu.Lock()
	defer s.serverLibSyncMu.Unlock()

	// Both the dropped rows and the ones kept as local libraries stop being this server's.
	var affected []model.Library

	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		libraries, err := tx.FindLibraries(ctx, nil)
		if err != nil {
			return err
		}

		for _, library := range libraries {
			if library.Type != model.LibraryServer || library.ServerID != id {
				continue
			}

			affected = append(affected, *library)

			if library.Path == "" {
				if err = tx.DeleteLibrary(ctx, library.ID); err != nil {
					return fmt.Errorf("delete server library row: %w", err)
				}

				continue
			}

			library.Type, library.ServerID, library.ServerLibraryID, library.URL = model.LibraryLocal, "", "", ""

			if err = tx.UpdateLibrary(ctx, library); err != nil {
				return fmt.Errorf("keep synced server library: %w", err)
			}
		}

		return tx.DeleteServer(ctx, id)
	}); err != nil {
		return fmt.Errorf("delete server: %w", err)
	}

	for i := range affected {
		s.forgetLibrary(&affected[i])
	}

	s.forgetServer(id)

	return nil
}

// FindServers returns all configured remote servers.
func (s *Service) FindServers(ctx context.Context) ([]*model.Server, error) {
	var servers []*model.Server

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		servers, err = tx.FindServers(ctx, nil)

		return err
	}); err != nil {
		return nil, fmt.Errorf("find servers: %w", err)
	}

	return servers, nil
}

// SyncServerLibraries refreshes a server's libraries: each gets a row here, rows for ones the server
// dropped are pruned, and the server's own settings are remembered for the rows to carry. A row's sync
// folder survives.
func (s *Service) SyncServerLibraries(ctx context.Context, serverID string) error {
	// Refreshes, server deletes and settings saves are serialized, so concurrent refreshes can't both
	// create the same row, an older listing can't overwrite newer settings, and a server deleted
	// meanwhile can't get its rows back.
	s.serverLibSyncMu.Lock()
	defer s.serverLibSyncMu.Unlock()

	admin, err := s.adminClient(ctx, serverID)
	if err != nil {
		return err
	}

	info, err := admin.FindAdminLibraries(ctx)
	if err != nil {
		return fmt.Errorf("list server libraries: %w", err)
	}

	remote := info.Libraries

	// A refresh is also when songs changed on the server by other clients get picked up.
	s.forgetServerSongs(serverID)

	s.serverMu.Lock()
	s.serverLibraries[serverID] = make(map[string]*model.Library, len(remote))
	for _, library := range remote {
		s.serverLibraries[serverID][library.ID] = library
	}
	s.serverMu.Unlock()

	all, err := s.FindLibraries(ctx)
	if err != nil {
		return err
	}

	diff := diffServerLibraries(serverID, remote, all)
	if len(diff.create) == 0 && len(diff.rename) == 0 && len(diff.prune) == 0 {
		return nil
	}

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		for _, row := range diff.create {
			if err := tx.CreateLibrary(ctx, row); err != nil {
				return fmt.Errorf("create server library row: %w", err)
			}
		}

		for _, row := range diff.rename {
			if err := tx.UpdateLibrary(ctx, row); err != nil {
				return fmt.Errorf("update server library row: %w", err)
			}
		}

		for _, row := range diff.prune {
			if err := tx.DeleteLibrary(ctx, row.ID); err != nil {
				return fmt.Errorf("prune server library row: %w", err)
			}
		}

		return nil
	}); err != nil {
		return fmt.Errorf("sync server libraries: %w", err)
	}

	for _, row := range diff.prune {
		s.forgetLibrary(row)
	}

	return nil
}

// TestServerConnection verifies that a server is reachable and the admin token is accepted, by
// listing its libraries through the admin API.
func (s *Service) TestServerConnection(ctx context.Context, url string, token string) error {
	admin := client.NewClient(url, token)

	if _, err := admin.FindAdminLibraries(ctx); err != nil {
		return fmt.Errorf("connect to server: %w", err)
	}

	return nil
}

// adminClient builds an authenticated admin API client for the given remote server.
func (s *Service) adminClient(ctx context.Context, serverID string) (*client.Client, error) {
	server, err := s.findServerByID(ctx, serverID)
	if err != nil {
		return nil, err
	}

	return client.NewClient(server.URL, server.Token), nil
}

// createServerLibrary creates a library on its server from library.ServerLibrary's settings, then fills
// library in with its row here, synced into library.Path when that's set.
func (s *Service) createServerLibrary(ctx context.Context, library *model.Library) error {
	// The sync folder is checked first, so a bad one can't leave a library created on the server.
	if err := s.checkLibraryFolder(ctx, library, ""); err != nil {
		return err
	}

	admin, err := s.adminClient(ctx, library.ServerID)
	if err != nil {
		return err
	}

	created, err := admin.CreateAdminLibrary(ctx, serverSettings(library, ""))
	if err != nil {
		return fmt.Errorf("create server library: %w", err)
	}

	// Rows for a server's libraries are only made by the refresh, which serializes making them.
	if err = s.SyncServerLibraries(ctx, library.ServerID); err != nil {
		return err
	}

	libraries, err := s.FindLibraries(ctx)
	if err != nil {
		return err
	}

	index := slices.IndexFunc(libraries, func(row *model.Library) bool {
		return row.ServerID == library.ServerID && row.ServerLibraryID == created.ID
	})
	if index < 0 {
		return fmt.Errorf("server library %s: %w", created.ID, model.ErrNoResult)
	}

	row := libraries[index]
	row.Path = library.Path

	if err = s.saveServerRow(ctx, row); err != nil {
		return err
	}

	*library = *s.describeLibrary(row)

	return nil
}

// deleteServerLibrary deletes a server library on its server; the caller deletes its row. A library the
// server, or the connection, is already gone for only needs its row deleted.
func (s *Service) deleteServerLibrary(ctx context.Context, library *model.Library) error {
	admin, err := s.adminClient(ctx, library.ServerID)
	if err == nil {
		err = admin.DeleteAdminLibrary(ctx, library.ServerLibraryID)
	}

	if err != nil && !errors.Is(err, model.ErrNoResult) {
		return fmt.Errorf("delete server library: %w", err)
	}

	s.forgetServerSongs(library.ServerID)

	return nil
}

// diffServerLibraries compares a server's libraries with the local rows mirroring them.
func diffServerLibraries(serverID string, remote []*model.Library, local []*model.Library) serverLibraryDiff {
	var diff serverLibraryDiff

	existing := make(map[string]*model.Library)
	for _, lib := range local {
		if lib.ServerID == serverID {
			existing[lib.ServerLibraryID] = lib
		}
	}

	remoteIDs := make(map[string]bool, len(remote))

	for _, serverLibrary := range remote {
		remoteIDs[serverLibrary.ID] = true

		row, ok := existing[serverLibrary.ID]
		if !ok {
			diff.create = append(diff.create, &model.Library{
				Name:            serverLibrary.Name,
				Type:            model.LibraryServer,
				ServerID:        serverID,
				ServerLibraryID: serverLibrary.ID,
			})

			continue
		}

		// Only the display name is authoritative on the server; keep all local-only fields.
		if row.Name != serverLibrary.Name {
			row.Name = serverLibrary.Name
			diff.rename = append(diff.rename, row)
		}
	}

	// A transient empty response must not wipe local rows, and a library the user has synced is never
	// auto-deleted.
	if len(remote) > 0 {
		for serverLibraryID, row := range existing {
			if !remoteIDs[serverLibraryID] && row.Path == "" {
				diff.prune = append(diff.prune, row)
			}
		}
	}

	return diff
}

// findServerByID returns a single remote server.
func (s *Service) findServerByID(ctx context.Context, id string) (*model.Server, error) {
	var server *model.Server

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		server, err = tx.FindServerByID(ctx, id)

		return err
	}); err != nil {
		return nil, fmt.Errorf("find server: %w", err)
	}

	return server, nil
}

// findServerSettings returns a server library's current settings on its server, from the last refresh
// when it has one.
func (s *Service) findServerSettings(ctx context.Context, admin *client.Client, library *model.Library) (*model.Library, error) {
	if library.ServerLibrary != nil {
		return library.ServerLibrary, nil
	}

	info, err := admin.FindAdminLibraries(ctx)
	if err != nil {
		return nil, fmt.Errorf("list server libraries: %w", err)
	}

	index := slices.IndexFunc(info.Libraries, func(row *model.Library) bool { return row.ID == library.ServerLibraryID })
	if index < 0 {
		return nil, fmt.Errorf("server library %s: %w", library.ServerLibraryID, model.ErrNoResult)
	}

	return info.Libraries[index], nil
}

// saveServerRow saves a server library's row: its name and the folder it syncs into.
func (s *Service) saveServerRow(ctx context.Context, row *model.Library) error {
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.UpdateLibrary(ctx, row)
	}); err != nil {
		return fmt.Errorf("update library: %w", err)
	}

	return nil
}

// serverSettings is the library to send its server: library.ServerLibrary's settings under library's
// name, with the given ID there.
func serverSettings(library *model.Library, serverLibraryID string) *model.Library {
	settings := model.Library{}
	if library.ServerLibrary != nil {
		settings = *library.ServerLibrary
	}

	settings.ID, settings.Name = serverLibraryID, library.Name
	settings.ServerID, settings.ServerLibraryID, settings.ServerLibrary = "", "", nil

	// The server's library keeps its own type; a new one is a folder on the server.
	if settings.Type == "" {
		settings.Type = model.LibraryLocal
	}

	return &settings
}

// updateServerLibrary saves a server library: its settings on the server when library.ServerLibrary is
// given or its name changed, then its name and sync folder here.
func (s *Service) updateServerLibrary(ctx context.Context, existing *model.Library, library *model.Library) error {
	// A new sync folder is checked first, so a bad one can't leave the server's settings changed.
	if library.Path != existing.Path {
		checked := *existing
		checked.Path = library.Path

		if err := s.checkLibraryFolder(ctx, &checked, existing.ID); err != nil {
			return err
		}
	}

	// The server owns a library's name (a refresh restores it), so a rename goes there with the server's
	// current settings, or fails while it's offline rather than renaming only the local row.
	if library.ServerLibrary != nil || library.Name != existing.Name {
		admin, err := s.adminClient(ctx, existing.ServerID)
		if err != nil {
			return err
		}

		if library.ServerLibrary == nil {
			if library.ServerLibrary, err = s.findServerSettings(ctx, admin, existing); err != nil {
				return err
			}
		}

		// See SyncServerLibraries.
		s.serverLibSyncMu.Lock()
		defer s.serverLibSyncMu.Unlock()

		updated, err := admin.UpdateAdminLibrary(ctx, serverSettings(library, existing.ServerLibraryID))
		if err != nil {
			return fmt.Errorf("update server library: %w", err)
		}

		s.serverMu.Lock()
		if s.serverLibraries[existing.ServerID] != nil {
			s.serverLibraries[existing.ServerID][updated.ID] = updated
		}
		s.serverMu.Unlock()
	}

	existing.Name, existing.Path = library.Name, library.Path

	return s.saveServerRow(ctx, existing)
}

// uploadDirs bundles ready-to-import song directories into a tar.zst archive and uploads it to a server
// library, which judges the songs by cleanup's rules (this instance's when nil), as for a server cleanup.
func (s *Service) uploadDirs(ctx context.Context, library *model.Library, cleanup *model.CleanupSettings, dirs []string) (*model.IngestResult, error) {
	admin, err := s.adminClient(ctx, library.ServerID)
	if err != nil {
		return nil, err
	}

	result, err := admin.UploadAdminArchive(ctx, library.ServerLibraryID, dirs, s.cleanupRules(cleanup))
	if err != nil {
		return nil, fmt.Errorf("upload to server library: %w", err)
	}

	return result, nil
}
