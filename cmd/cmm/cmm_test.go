package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	acceptAny  = "*/*"
	acceptPage = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
)

// TestAppRoutes checks that loading an app route serves the app, so a reload off the dashboard doesn't 404. Anything else, such as
// the dev server's extensionless modules, reaches the files as requested.
func TestAppRoutes(t *testing.T) {
	handler := appRoutes(application.AssetFileServerFS(fstest.MapFS{
		"index.html":    {Data: []byte("app")},
		"assets/app.js": {Data: []byte("js")},
	}))

	tests := []struct {
		path   string
		accept string
		body   string
		status int
	}{
		{path: "/settings", accept: acceptPage, status: http.StatusOK, body: "app"},
		{path: "/library/abc", accept: acceptPage, status: http.StatusOK, body: "app"},
		{path: "/assets/app.js", accept: acceptAny, status: http.StatusOK, body: "js"},
		{path: "/assets/missing.js", accept: acceptPage, status: http.StatusNotFound},
		{path: "/@vite/client", accept: acceptAny, status: http.StatusNotFound},
		{path: "/wails/unknown", accept: acceptPage, status: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, http.NoBody)
			req.Header.Set("Accept", tt.accept)

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != tt.status || (tt.body != "" && rr.Body.String() != tt.body) {
				t.Errorf("%s (%s): %d %q, want %d %q", tt.path, tt.accept, rr.Code, rr.Body.String(), tt.status, tt.body)
			}
		})
	}
}
