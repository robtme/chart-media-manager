package sqlite

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// createTestLibrary seeds a library and returns it (with its generated ID).
func createTestLibrary(t *testing.T, db *Service) *model.Library {
	t.Helper()

	ctx := t.Context()
	library := getDefaultLibrary()

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateLibrary(ctx, library)
	}); err != nil {
		t.Fatal(err)
	}

	return library
}

// getDefaultLibrary returns a valid local library for use in tests.
func getDefaultLibrary() *model.Library {
	return &model.Library{
		Name: "Test Library",
		Path: "/tmp/test-library",
		Type: model.LibraryLocal,
	}
}

func TestCreateLibrary(t *testing.T) {
	ctx := t.Context()

	tests := []struct {
		name    string
		library *model.Library
		wantErr bool
	}{
		{name: "ValidLocal", library: getDefaultLibrary(), wantErr: false},
		{
			name:    "ValidRemote",
			library: &model.Library{Name: "Remote", Type: model.LibraryRemote, URL: "http://example.com"},
			wantErr: false,
		},
		{
			name:    "MissingName",
			library: func() *model.Library { l := getDefaultLibrary(); l.Name = ""; return l }(),
			wantErr: true,
		},
		{
			name:    "LocalMissingPath",
			library: func() *model.Library { l := getDefaultLibrary(); l.Path = ""; return l }(),
			wantErr: true,
		},
		{
			name:    "InvalidType",
			library: &model.Library{Name: "Bad", Type: "nonsense", Path: "/tmp/x"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := MustOpenDB(t)

			err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				err := tx.CreateLibrary(ctx, tt.library)
				if (err != nil) != tt.wantErr {
					return fmt.Errorf("CreateLibrary() error = %w, wantErr %v", err, tt.wantErr)
				}

				if err == nil {
					if tt.library.ID == "" {
						return errors.New("CreateLibrary() did not populate ID")
					}

					var found *model.Library
					found, err = tx.FindLibraryByID(ctx, tt.library.ID)
					if err != nil {
						return fmt.Errorf("FindLibraryByID() error = %w", err)
					}

					if diff := cmp.Diff(tt.library, found); diff != "" {
						return fmt.Errorf("library mismatch (-want +got):\n%s", diff)
					}
				}

				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeleteLibrary(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	library := createTestLibrary(t, db)

	tests := []struct {
		wantErr error
		name    string
		id      string
	}{
		{name: "Valid", id: library.ID},
		// Writes against an ID that doesn't exist must say so, or callers report success and cache a phantom.
		{name: "MissingRow", id: "does-not-exist", wantErr: model.ErrNoResult},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				if err := tx.DeleteLibrary(ctx, tt.id); err != nil {
					return err
				}

				if _, err := tx.FindLibraryByID(ctx, tt.id); err == nil {
					return errors.New("FindLibraryByID() after delete: expected error, got nil")
				}

				return nil
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("DeleteLibrary() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestFindLibraries(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)

	var lastID string

	for i := range 3 {
		lib := getDefaultLibrary()
		lib.Name = fmt.Sprintf("Library %d", i)
		lib.Path = fmt.Sprintf("/tmp/library-%d", i)

		if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
			return tx.CreateLibrary(ctx, lib)
		}); err != nil {
			t.Fatal(err)
		}

		lastID = lib.ID
	}

	if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
		libraries, err := tx.FindLibraries(ctx, nil)
		if err != nil {
			return err
		}

		if len(libraries) != 3 {
			return fmt.Errorf("FindLibraries() got %d, want 3", len(libraries))
		}

		if libraries, err = tx.FindLibraries(ctx, &model.LibraryFilter{ID: lastID}); err != nil {
			return err
		}

		if len(libraries) != 1 || libraries[0].ID != lastID {
			return fmt.Errorf("FindLibraries(ID) got %d libraries, want the one with that ID", len(libraries))
		}

		return nil
	}); err != nil {
		t.Error(err)
	}
}

func TestFindLibraryByID(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	library := createTestLibrary(t, db)

	tests := []struct {
		name    string
		id      string
		wantErr bool
	}{
		{name: "Found", id: library.ID, wantErr: false},
		{name: "NotFound", id: "does-not-exist", wantErr: true},
		{name: "MissingID", id: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				found, err := tx.FindLibraryByID(ctx, tt.id)
				if (err != nil) != tt.wantErr {
					return fmt.Errorf("FindLibraryByID() error = %w, wantErr %v", err, tt.wantErr)
				}

				if err == nil && found.ID != tt.id {
					return fmt.Errorf("FindLibraryByID() got = %v, want %v", found.ID, tt.id)
				}

				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestUpdateLibrary(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)

	renamed := createTestLibrary(t, db)
	renamed.Name = "Renamed Library"
	renamed.Shared = true

	missing := getDefaultLibrary()
	missing.ID = "does-not-exist"

	tests := []struct {
		wantErr error
		library *model.Library
		name    string
	}{
		{name: "Valid", library: renamed},
		// Writes against an ID that doesn't exist must say so, or callers report success and cache a phantom.
		{name: "MissingRow", library: missing, wantErr: model.ErrNoResult},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				if err := tx.UpdateLibrary(ctx, tt.library); err != nil {
					return err
				}

				found, err := tx.FindLibraryByID(ctx, tt.library.ID)
				if err != nil {
					return fmt.Errorf("FindLibraryByID() error = %w", err)
				}

				if diff := cmp.Diff(tt.library, found); diff != "" {
					return fmt.Errorf("library mismatch (-want +got):\n%s", diff)
				}

				return nil
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateLibrary() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
