// Package sqlite provides the SQLite database service, wiring the project's
// transaction types and migrations onto litex.
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/litex"
	"github.com/rs/zerolog"
)

//go:embed migrations/*.sql
var migrations embed.FS

var _ domain.Database = (*Service)(nil)

// ReadTX is the project-specific read-only transaction.
type ReadTX struct {
	*litex.BaseTX
}

// WriteTX is the project-specific read-write transaction.
type WriteTX struct {
	*ReadTX
}

// Service represents a SQLite database service.
type Service struct {
	*litex.Service
}

// NewDB creates a new SQLite database service.
func NewDB(dsn string, logger zerolog.Logger) *Service {
	return &Service{Service: litex.NewDB(dsn, logger)}
}

// CommitRead opens a read-only database transaction.
func (s *Service) CommitRead(ctx context.Context, fn func(tx domain.ReadTX) error) error {
	return s.Service.CommitRead(
		ctx,
		func(base *litex.BaseTX) any { return &ReadTX{BaseTX: base} },
		//nolint:errcheck // Simple wrapper.
		func(tx any) error { return fn(tx.(*ReadTX)) },
	)
}

// CommitWrite opens a read-write database transaction.
func (s *Service) CommitWrite(ctx context.Context, fn func(tx domain.WriteTX) error) error {
	return s.Service.CommitWrite(
		ctx,
		func(base *litex.BaseTX) any { return &WriteTX{ReadTX: &ReadTX{BaseTX: base}} },
		//nolint:errcheck // Simple wrapper.
		func(tx any) error { return fn(tx.(*WriteTX)) },
	)
}

// Open opens the database connections and applies any pending migrations.
func (s *Service) Open() error {
	if err := s.Service.Open(); err != nil {
		return err
	}

	// litex reads the migration versions from the filenames.
	return s.Service.Migrate(context.Background(), migrations)
}

// Reset wipes every table and re-applies the migrations. The connections are left open: litex's
// Service is single-use, so the database is emptied in place rather than closed and reopened.
func (s *Service) Reset() error {
	// Detached from any caller: a cancelled reset would leave the database with no schema at all.
	ctx := context.Background()

	if err := s.CommitWrite(ctx, func(tx domain.WriteTX) error {
		w, ok := tx.(*WriteTX)
		if !ok {
			return fmt.Errorf("unexpected transaction type %T", tx)
		}

		// Deferring foreign key enforcement to commit lets the tables drop in any order; by then
		// there is nothing left to violate.
		if _, err := w.Exec(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return fmt.Errorf("defer foreign keys: %w", err)
		}

		var tables []string

		if err := w.Find(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`, nil, func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return fmt.Errorf("scan: %w", err)
			}

			tables = append(tables, name)

			return nil
		}); err != nil {
			return fmt.Errorf("list tables: %w", err)
		}

		for _, table := range tables {
			// Names come from sqlite_master, so quoting is all that is needed here.
			if _, err := w.Exec(ctx, `DROP TABLE IF EXISTS "`+table+`"`); err != nil {
				return fmt.Errorf("drop table %s: %w", table, err)
			}
		}

		if _, err := w.Exec(ctx, `PRAGMA user_version = 0`); err != nil {
			return fmt.Errorf("reset schema version: %w", err)
		}

		return nil
	}); err != nil {
		return fmt.Errorf("wipe database: %w", err)
	}

	return s.Service.Migrate(ctx, migrations)
}
