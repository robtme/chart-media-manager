package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"uuid"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/litex"
)

// libraryColumns lists the libraries table's columns in the order FindLibraries scans them.
const libraryColumns = "id, name, path, type, url, shared, token, ip, port, archivePath, serverID, serverLibraryID"

// CreateLibrary inserts a library, generating its ID (a UUIDv7) unless one is set.
func (w *WriteTX) CreateLibrary(ctx context.Context, library *model.Library) error {
	if library.ID == "" {
		library.ID = uuid.NewV7().String()
	}

	if err := library.Validate(); err != nil {
		return fmt.Errorf("validate library: %w", err)
	}

	if _, err := w.Exec(ctx, `INSERT INTO libraries (`+libraryColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		library.ID, library.Name, library.Path, library.Type, library.URL, library.Shared, library.Token, library.IP, library.Port, library.ArchivePath, library.ServerID, library.ServerLibraryID); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// DeleteLibrary deletes a library, or returns model.ErrNoResult when it doesn't exist.
func (w *WriteTX) DeleteLibrary(ctx context.Context, id string) error {
	if _, err := w.FindLibraryByID(ctx, id); err != nil {
		return fmt.Errorf("find: %w", err)
	}

	if _, err := w.Exec(ctx, `DELETE FROM libraries WHERE id = ?`, id); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// FindLibraries finds the libraries matching filter, or every library when it's nil.
func (r *ReadTX) FindLibraries(ctx context.Context, filter *model.LibraryFilter) ([]*model.Library, error) {
	if filter == nil {
		filter = &model.LibraryFilter{}
	}

	stmt, args, err := litex.BuildQuery("libraries", "id", libraryColumns, nil,
		func(where []string, args []any) ([]string, []any) {
			if filter.ID != "" {
				where, args = append(where, litex.Where("id", litex.OpExact)), append(args, filter.ID)
			}

			return where, args
		})
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}

	libraries := make([]*model.Library, 0)

	if err = r.Find(ctx, stmt, args, func(rows *sql.Rows) error {
		return scanLibrary(rows, &libraries)
	}); err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}

	return libraries, nil
}

// FindLibraryByID finds a library, or returns model.ErrNoResult.
func (r *ReadTX) FindLibraryByID(ctx context.Context, id string) (*model.Library, error) {
	if id == "" {
		return nil, model.ErrMissingID
	}

	libraries, err := r.FindLibraries(ctx, &model.LibraryFilter{ID: id})
	if err != nil {
		return nil, err
	}

	if len(libraries) == 0 {
		return nil, model.ErrNoResult
	}

	return libraries[0], nil
}

// UpdateLibrary saves every field of an existing library.
func (w *WriteTX) UpdateLibrary(ctx context.Context, library *model.Library) error {
	if err := library.Validate(); err != nil {
		return fmt.Errorf("validate library: %w", err)
	}

	if _, err := w.FindLibraryByID(ctx, library.ID); err != nil {
		return fmt.Errorf("find: %w", err)
	}

	query, args, err := litex.UpdateQuery("libraries", func(fields []string, args []any) ([]string, []any) {
		fields, args = append(fields, "name"), append(args, library.Name)
		fields, args = append(fields, "path"), append(args, library.Path)
		fields, args = append(fields, "type"), append(args, library.Type)
		fields, args = append(fields, "url"), append(args, library.URL)
		fields, args = append(fields, "shared"), append(args, library.Shared)
		fields, args = append(fields, "token"), append(args, library.Token)
		fields, args = append(fields, "ip"), append(args, library.IP)
		fields, args = append(fields, "port"), append(args, library.Port)
		fields, args = append(fields, "archivePath"), append(args, library.ArchivePath)
		fields, args = append(fields, "serverID"), append(args, library.ServerID)
		fields, args = append(fields, "serverLibraryID"), append(args, library.ServerLibraryID)

		return fields, args
	})
	if err != nil {
		return fmt.Errorf("build update: %w", err)
	}

	args = append(args, library.ID)
	if _, err = w.Exec(ctx, query+" WHERE id = ?", args...); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// scanLibrary scans one libraryColumns row onto libraries.
func scanLibrary(rows *sql.Rows, libraries *[]*model.Library) error {
	var lib model.Library
	if err := rows.Scan(&lib.ID, &lib.Name, &lib.Path, &lib.Type, &lib.URL, &lib.Shared, &lib.Token, &lib.IP, &lib.Port, &lib.ArchivePath, &lib.ServerID, &lib.ServerLibraryID); err != nil {
		return fmt.Errorf("scan: %w", err)
	}

	*libraries = append(*libraries, &lib)

	return nil
}
