package sqlite

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// createTestServer seeds a server and returns it (with its generated ID).
func createTestServer(t *testing.T, db *Service) *model.Server {
	t.Helper()

	ctx := t.Context()
	server := getDefaultServer()

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateServer(ctx, server)
	}); err != nil {
		t.Fatal(err)
	}

	return server
}

// getDefaultServer returns a valid server for use in tests.
func getDefaultServer() *model.Server {
	return &model.Server{
		Name:  "Home Server",
		URL:   "http://192.168.1.10:3344",
		Token: "secret-token",
	}
}

func TestCreateServer(t *testing.T) {
	ctx := t.Context()

	tests := []struct {
		name    string
		server  *model.Server
		wantErr bool
	}{
		{name: "Valid", server: getDefaultServer(), wantErr: false},
		{
			name:    "MissingName",
			server:  func() *model.Server { s := getDefaultServer(); s.Name = ""; return s }(),
			wantErr: true,
		},
		{
			name:    "MissingURL",
			server:  func() *model.Server { s := getDefaultServer(); s.URL = ""; return s }(),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := MustOpenDB(t)

			err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				err := tx.CreateServer(ctx, tt.server)
				if (err != nil) != tt.wantErr {
					return fmt.Errorf("CreateServer() error = %w, wantErr %v", err, tt.wantErr)
				}

				if err == nil {
					if tt.server.ID == "" {
						return errors.New("CreateServer() did not populate ID")
					}

					var found *model.Server
					found, err = tx.FindServerByID(ctx, tt.server.ID)
					if err != nil {
						return fmt.Errorf("FindServerByID() error = %w", err)
					}

					if diff := cmp.Diff(tt.server, found); diff != "" {
						return fmt.Errorf("server mismatch (-want +got):\n%s", diff)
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

func TestDeleteServer(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	server := createTestServer(t, db)

	tests := []struct {
		name    string
		id      string
		wantErr bool
	}{
		{name: "ValidDelete", id: server.ID, wantErr: false},
		{name: "NotFound", id: "does-not-exist", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				if err := tx.DeleteServer(ctx, tt.id); (err != nil) != tt.wantErr {
					return fmt.Errorf("DeleteServer() error = %w, wantErr %v", err, tt.wantErr)
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFindServerByID(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	server := createTestServer(t, db)

	tests := []struct {
		name    string
		id      string
		wantErr bool
	}{
		{name: "Found", id: server.ID, wantErr: false},
		{name: "NotFound", id: "does-not-exist", wantErr: true},
		{name: "MissingID", id: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				found, err := tx.FindServerByID(ctx, tt.id)
				if (err != nil) != tt.wantErr {
					return fmt.Errorf("FindServerByID() error = %w, wantErr %v", err, tt.wantErr)
				}

				if err == nil && found.ID != tt.id {
					return fmt.Errorf("FindServerByID() got = %v, want %v", found.ID, tt.id)
				}

				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestFindServers(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)

	var lastID string

	for i := range 2 {
		server := getDefaultServer()
		server.Name = fmt.Sprintf("Server %d", i)

		if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
			return tx.CreateServer(ctx, server)
		}); err != nil {
			t.Fatal(err)
		}

		lastID = server.ID
	}

	if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
		servers, err := tx.FindServers(ctx, nil)
		if err != nil {
			return err
		}

		if len(servers) != 2 {
			return fmt.Errorf("FindServers() got %d, want 2", len(servers))
		}

		if servers, err = tx.FindServers(ctx, &model.ServerFilter{ID: lastID}); err != nil {
			return err
		}

		if len(servers) != 1 || servers[0].ID != lastID {
			return fmt.Errorf("FindServers(ID) got %d servers, want the one with that ID", len(servers))
		}

		return nil
	}); err != nil {
		t.Error(err)
	}
}
