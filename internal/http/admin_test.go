package http

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

func TestCreateLibrary(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantTyp model.LibraryType
	}{
		{name: "a posted ID is ignored", body: `{"id":"../../..","name":"Lib","path":"/songs"}`, wantTyp: model.LibraryLocal},
		{name: "a posted type is ignored", body: `{"name":"Lib","path":"/songs","type":"remote"}`, wantTyp: model.LibraryLocal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logic := &mockLogic{}
			server := New(zerolog.Nop(), logic, "token")

			req := httptest.NewRequest(http.MethodPost, "/admin/libraries", strings.NewReader(tt.body))
			req.Header.Set("Accept", "application/json")
			req.Header.Set("Authorization", "Bearer token")
			req.Header.Set("Content-Type", "application/json")

			rr := httptest.NewRecorder()
			server.router.Adapter().ServeHTTP(rr, req)

			if rr.Code != http.StatusCreated || logic.created == nil {
				t.Fatalf("status = %d, created = %v (body=%q), want 201 and a created library", rr.Code, logic.created, rr.Body.String())
			}

			if logic.created.ID != "" {
				t.Errorf("CreateLibrary received ID %q, want it empty", logic.created.ID)
			}

			if logic.created.Type != tt.wantTyp {
				t.Errorf("CreateLibrary received type %q, want %q", logic.created.Type, tt.wantTyp)
			}
		})
	}
}

func TestFindLibraries(t *testing.T) {
	const adminToken = "super-secret"

	tests := []struct {
		name       string
		serverTok  string
		query      string
		authHeader string
		wantStatus int
	}{
		{name: "AdminDisabled", serverTok: "", authHeader: "Bearer " + adminToken, wantStatus: http.StatusNotFound},
		{name: "MissingToken", serverTok: adminToken, authHeader: "", wantStatus: http.StatusUnauthorized},
		{name: "WrongToken", serverTok: adminToken, authHeader: "Bearer nope", wantStatus: http.StatusUnauthorized},
		{name: "ValidToken", serverTok: adminToken, authHeader: "Bearer " + adminToken, wantStatus: http.StatusOK},
		{name: "TokenInQuery", serverTok: adminToken, query: "?token=" + adminToken, wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logic := &mockLogic{libraries: []*model.Library{{ID: "lib-1", Name: "Lib"}}}
			server := New(zerolog.Nop(), logic, tt.serverTok)

			req := httptest.NewRequest(http.MethodGet, "/admin/libraries"+tt.query, http.NoBody)
			req.Header.Set("Accept", "application/json")
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rr := httptest.NewRecorder()
			server.router.Adapter().ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (body=%q)", rr.Code, tt.wantStatus, rr.Body.String())
			}
		})
	}

	// The listing tells clients whether the server converts Rock Band packages, so they upload them raw.
	t.Run("ReportsOnyx", func(t *testing.T) {
		for onyxPath, want := range map[string]bool{"": false, "/opt/onyx/AppRun": true} {
			server := New(zerolog.Nop(), &mockLogic{onyxPath: onyxPath}, "token")

			req := httptest.NewRequest(http.MethodGet, "/admin/libraries", http.NoBody)
			req.Header.Set("Accept", "application/json")
			req.Header.Set("Authorization", "Bearer token")

			rr := httptest.NewRecorder()
			server.router.Adapter().ServeHTTP(rr, req)

			var body model.LibrariesResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil || body.Onyx != want {
				t.Errorf("onyx path %q: body %s (err %v), want onyx %v", onyxPath, rr.Body.String(), err, want)
			}
		}
	})
}

// Song folders reveal the host's folder layout, so they never leave the server.
func TestFindLibrarySongs(t *testing.T) {
	const token = "secret"

	logic := &mockLogic{songs: []*model.Song{{ID: "song-1", LibraryID: "lib-1", Directory: "/home/alice/Songs/Wall", Name: "Wall"}}}
	server := New(zerolog.Nop(), logic, token)

	req := httptest.NewRequest(http.MethodGet, "/admin/libraries/lib-1/songs", http.NoBody)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	rr := httptest.NewRecorder()
	server.router.Adapter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), "/home/alice") {
		t.Fatalf("status %d, body %s; want 200 with no song paths", rr.Code, rr.Body.String())
	}
}

// Song archives run to hundreds of MB, far past Huma's 1 MB default, and carry the client's cleanup rules.
func TestUploadArchive(t *testing.T) {
	const token = "secret"

	logic := &mockLogic{}
	server := New(zerolog.Nop(), logic, token)
	archive := make([]byte, 3<<20)

	var body bytes.Buffer

	form := multipart.NewWriter(&body)
	if err := form.WriteField("cleanup", `{"identicalNotesIgnored":["Keyboard"]}`); err != nil {
		t.Fatal(err)
	}

	part, err := form.CreateFormFile("archive", "songs.tar.zst")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = part.Write(archive); err != nil {
		t.Fatal(err)
	}

	if err = form.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/libraries/lib-1/upload", &body)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", form.FormDataContentType())

	rr := httptest.NewRecorder()
	server.router.Adapter().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK || logic.uploaded != int64(len(archive)) {
		t.Fatalf("status %d, imported %d bytes (body=%q); want 200 and %d bytes", rr.Code, logic.uploaded, rr.Body.String(), len(archive))
	}

	if logic.cleanup == nil || !slices.Equal(logic.cleanup.IdenticalNotesIgnored, []string{"Keyboard"}) {
		t.Fatalf("cleanup = %+v, want the uploaded rules", logic.cleanup)
	}
}
