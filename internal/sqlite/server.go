package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"uuid"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/litex"
)

// serverColumns lists the servers table's columns in the order FindServers scans them.
const serverColumns = "id, name, url, token"

// CreateServer inserts a server connection, generating its ID (a UUIDv7) unless one is set.
func (w *WriteTX) CreateServer(ctx context.Context, server *model.Server) error {
	if server.ID == "" {
		server.ID = uuid.NewV7().String()
	}

	if err := server.Validate(); err != nil {
		return fmt.Errorf("validate server: %w", err)
	}

	if _, err := w.Exec(ctx, `INSERT INTO servers (`+serverColumns+`) VALUES (?, ?, ?, ?)`,
		server.ID, server.Name, server.URL, server.Token); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// DeleteServer deletes a server connection, or returns model.ErrNoResult when it doesn't exist.
func (w *WriteTX) DeleteServer(ctx context.Context, id string) error {
	if _, err := w.FindServerByID(ctx, id); err != nil {
		return fmt.Errorf("find: %w", err)
	}

	if _, err := w.Exec(ctx, `DELETE FROM servers WHERE id = ?`, id); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// FindServerByID finds a server connection, or returns model.ErrNoResult.
func (r *ReadTX) FindServerByID(ctx context.Context, id string) (*model.Server, error) {
	if id == "" {
		return nil, model.ErrMissingID
	}

	servers, err := r.FindServers(ctx, &model.ServerFilter{ID: id})
	if err != nil {
		return nil, err
	}

	if len(servers) == 0 {
		return nil, model.ErrNoResult
	}

	return servers[0], nil
}

// FindServers finds the server connections matching filter, or every one when it's nil.
func (r *ReadTX) FindServers(ctx context.Context, filter *model.ServerFilter) ([]*model.Server, error) {
	if filter == nil {
		filter = &model.ServerFilter{}
	}

	stmt, args, err := litex.BuildQuery("servers", "id", serverColumns, nil,
		func(where []string, args []any) ([]string, []any) {
			if filter.ID != "" {
				where, args = append(where, litex.Where("id", litex.OpExact)), append(args, filter.ID)
			}

			return where, args
		})
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}

	servers := make([]*model.Server, 0)

	if err = r.Find(ctx, stmt, args, func(rows *sql.Rows) error {
		return scanServer(rows, &servers)
	}); err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}

	return servers, nil
}

// scanServer scans one serverColumns row onto servers.
func scanServer(rows *sql.Rows, servers *[]*model.Server) error {
	var server model.Server
	if err := rows.Scan(&server.ID, &server.Name, &server.URL, &server.Token); err != nil {
		return fmt.Errorf("scan: %w", err)
	}

	*servers = append(*servers, &server)

	return nil
}
