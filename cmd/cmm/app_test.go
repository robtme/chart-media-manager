package main

import (
	"context"
	"errors"
	"fmt"
	stdnet "net"
	"testing"

	"github.com/robtme/chart-media-manager/internal/logic"
	"github.com/robtme/chart-media-manager/internal/sqlite"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

func freePort(t *testing.T) uint16 {
	t.Helper()

	listener, err := stdnet.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	return uint16(listener.Addr().(*stdnet.TCPAddr).Port)
}

func newTestApp(t *testing.T) (*App, *logic.Service) {
	t.Helper()

	// The service resolves its config dir from the home directory, and ResetDatabase deletes under it.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())

	db := sqlite.NewDB(":memory:", zerolog.Logger{})
	if err := db.Open(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	lg, err := logic.New(zerolog.Logger{}, db, "", "test")
	if err != nil {
		t.Fatal(err)
	}

	app := newApp(lg, zerolog.Nop())
	app.ctx = context.Background()

	t.Cleanup(app.shutdownSharing)

	return app, lg
}

func createLibrary(t *testing.T, app *App, name string, port uint16) *model.Library {
	t.Helper()

	library := &model.Library{Name: name, Path: t.TempDir(), ArchivePath: t.TempDir(), Type: model.LibraryLocal, IP: "127.0.0.1", Port: port}
	if err := app.logic.CreateLibrary(app.ctx, library); err != nil {
		t.Fatal(err)
	}

	return library
}

// TestMarshalError checks that tagged errors, wrapped or not, become their code.
func TestMarshalError(t *testing.T) {
	tests := []struct {
		err  error
		name string
		want string
	}{
		{name: "Canceled", err: context.Canceled, want: `{"code":"canceled"}`},
		{name: "Wrapped", err: fmt.Errorf("sync: %w", logic.ErrSyncDeleteAll), want: `{"code":"syncDeletesAll"}`},
		{name: "PathHasSongs", err: model.ErrLibraryPathHasSongs, want: `{"code":"libraryPathHasSongs"}`},
		{name: "Untagged", err: errors.New("boom"), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(marshalError(tt.err)); got != tt.want {
				t.Errorf("marshalError() = %q, want %q", got, tt.want)
			}
		})
	}
}
