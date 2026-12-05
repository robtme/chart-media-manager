package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/litex"
	"github.com/rs/zerolog"
)

// MustCloseDB closes the Service. Fatal on error.
func MustCloseDB(tb testing.TB, db *Service) {
	tb.Helper()

	if err := db.Close(); err != nil {
		tb.Fatal(err)
	}
}

// MustOpenDB returns a new, open Service. Fatal on error.
func MustOpenDB(tb testing.TB) *Service {
	tb.Helper()

	// Write to an in-memory database by default.
	db := NewDB(litex.MemoryDSN, zerolog.Logger{})
	if err := db.Open(); err != nil {
		tb.Fatal(err)
	}

	return db
}

func TestNewDB(t *testing.T) {
	db := MustOpenDB(t)
	MustCloseDB(t, db)
}

// TestReset verifies that Reset drops the existing rows and leaves a usable, re-migrated schema.
func TestReset(t *testing.T) {
	db := MustOpenDB(t)
	defer MustCloseDB(t, db)

	ctx := context.Background()

	library := createTestLibrary(t, db)

	if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
		_, err := tx.FindLibraryByID(ctx, library.ID)

		return err
	}); err != nil {
		t.Fatalf("find library before reset: %v", err)
	}

	if err := db.Reset(); err != nil {
		t.Fatalf("reset: %v", err)
	}

	if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
		if _, err := tx.FindLibraryByID(ctx, library.ID); !errors.Is(err, model.ErrNoResult) {
			t.Errorf("find library after reset = %v, want %v", err, model.ErrNoResult)
		}

		return nil
	}); err != nil {
		t.Fatalf("read after reset: %v", err)
	}

	// The schema is back, so a fresh write succeeds.
	createTestLibrary(t, db)
}
