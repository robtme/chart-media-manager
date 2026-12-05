package main

import "testing"

func TestDeleteLibrary(t *testing.T) {
	app, _ := newTestApp(t)
	library := createLibrary(t, app, "A", freePort(t))

	if _, err := app.ShareLibrary(t.Context(), library.ID); err != nil {
		t.Fatal(err)
	}

	if err := app.DeleteLibrary(t.Context(), library.ID); err != nil {
		t.Fatal(err)
	}

	if len(app.servers) != 0 {
		t.Fatalf("servers=%d after deleting the only shared library, want 0", len(app.servers))
	}
}
