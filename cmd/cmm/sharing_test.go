package main

import (
	stdnet "net"
	"strconv"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestGetShareURL(t *testing.T) {
	app, lg := newTestApp(t)
	port := freePort(t)
	a := createLibrary(t, app, "A", port)
	b := createLibrary(t, app, "B", port)

	if _, err := app.ShareLibrary(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}

	// Viewing another library's share state must not share it.
	if url, err := app.GetShareURL(t.Context(), b.ID); err != nil || url != "" {
		t.Fatalf("GetShareURL(unshared) = %q, %v", url, err)
	}

	if lib, _ := lg.FindLibraryByID(app.ctx, b.ID); lib.Shared {
		t.Fatal("reading share state marked the library shared")
	}

	if url, err := app.GetShareURL(t.Context(), a.ID); err != nil || url == "" {
		t.Fatalf("GetShareURL(shared) = %q, %v", url, err)
	}

	// As when a share fails to resume at launch: recorded shared, but nothing listening.
	if err := app.stopServer(http.ListenAddress(a)); err != nil {
		t.Fatal(err)
	}

	if url, err := app.GetShareURL(t.Context(), a.ID); err != nil || url != "" {
		t.Fatalf("GetShareURL(not running) = %q, %v, want no URL", url, err)
	}
}

func TestShareLibrary(t *testing.T) {
	t.Run("URL carries the port and token", func(t *testing.T) {
		app, _ := newTestApp(t)
		port := freePort(t)
		library := createLibrary(t, app, "A", port)

		url, err := app.ShareLibrary(t.Context(), library.ID)
		if err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(url, ":"+strconv.Itoa(int(port))+"?token=") {
			t.Fatalf("share URL %q missing port or token", url)
		}
	})

	t.Run("port in use", func(t *testing.T) {
		app, lg := newTestApp(t)

		busy, err := stdnet.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer busy.Close()

		port := uint16(busy.Addr().(*stdnet.TCPAddr).Port)
		library := createLibrary(t, app, "A", port)

		if _, err = app.ShareLibrary(t.Context(), library.ID); err == nil {
			t.Fatal("sharing on a port in use succeeded")
		}

		if lib, _ := lg.FindLibraryByID(app.ctx, library.ID); lib.Shared {
			t.Fatal("library left marked shared after the server failed to start")
		}
	})
}

func TestStopSharing(t *testing.T) {
	app, _ := newTestApp(t)
	port := freePort(t)
	a := createLibrary(t, app, "A", port)
	b := createLibrary(t, app, "B", port)

	for _, library := range []*model.Library{a, b} {
		if _, err := app.ShareLibrary(t.Context(), library.ID); err != nil {
			t.Fatal(err)
		}
	}

	// Stopping A keeps the server up for B on the same address.
	if err := app.StopSharing(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}

	if len(app.servers) != 1 {
		t.Fatalf("servers=%d after unsharing one of two libraries, want 1", len(app.servers))
	}

	if err := app.StopSharing(t.Context(), b.ID); err != nil {
		t.Fatal(err)
	}

	if len(app.servers) != 0 {
		t.Fatalf("servers=%d after unsharing every library, want 0", len(app.servers))
	}
}
