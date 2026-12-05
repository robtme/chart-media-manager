package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

type mockLogic struct {
	domain.Logic

	version   string
	libraries []*model.Library
	songs     []*model.Song
	cleanup   *model.CleanupSettings
	created   *model.Library
	onyxPath  string
	uploaded  int64
}

func (m *mockLogic) GetOnyxStatus() model.OnyxStatus {
	return model.OnyxStatus{Path: m.onyxPath}
}

func (m *mockLogic) CreateLibrary(_ context.Context, library *model.Library) error {
	created := *library
	m.created = &created
	library.ID = "generated"

	return nil
}

func (m *mockLogic) FindLibraries(_ context.Context) ([]*model.Library, error) {
	return m.libraries, nil
}

func (m *mockLogic) FindLibraryByID(_ context.Context, id string) (*model.Library, error) {
	for _, library := range m.libraries {
		if library.ID == id {
			return library, nil
		}
	}

	return nil, model.ErrNoResult
}

func (m *mockLogic) FindSongByID(_ context.Context, id string) (*model.Song, error) {
	for _, song := range m.songs {
		if song.ID == id {
			songCopy := *song

			return &songCopy, nil
		}
	}

	return nil, model.ErrNoResult
}

func (m *mockLogic) FindSongsByLibraryID(_ context.Context, libraryID string, filter *model.SongFilter) ([]*model.Song, error) {
	var songs []*model.Song

	for _, song := range m.songs {
		if song.LibraryID == libraryID && (filter == nil || filter.Archived == nil || song.Archived == *filter.Archived) {
			songCopy := *song
			songs = append(songs, &songCopy)
		}
	}

	return songs, nil
}

func (m *mockLogic) GetSongAlbumArt(_ context.Context, _ string, _ string) (string, error) {
	return "data:image/png;base64,", nil
}

func (m *mockLogic) GetVersion() string {
	return m.version
}

func (m *mockLogic) ImportSongsToLibrary(_ context.Context, _ string, paths []string, cleanup *model.CleanupSettings) (*model.IngestResult, error) {
	info, err := os.Stat(paths[0])
	if err != nil {
		return nil, err
	}

	m.uploaded = info.Size()
	m.cleanup = cleanup

	return &model.IngestResult{Added: 1}, nil
}

func get(server *Server, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, http.NoBody)
	req.Header.Set("Accept", "application/json")

	rr := httptest.NewRecorder()
	server.router.Adapter().ServeHTTP(rr, req)

	return rr
}

func TestFindVersion(t *testing.T) {
	logic := &mockLogic{version: "1.2.3"}
	server := New(zerolog.Nop(), logic, "")

	req := httptest.NewRequest(http.MethodGet, "/version", http.NoBody)
	req.Header.Set("Accept", "application/json")
	rr := httptest.NewRecorder()

	server.router.Adapter().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", rr.Code, rr.Body.String())
	}

	var got map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}

	if got["version"] != "1.2.3" {
		t.Errorf("version = %q, want 1.2.3", got["version"])
	}
}

// Every admin operation must declare a security scheme, or authorize would serve it to anyone.
func TestNew(t *testing.T) {
	server := New(zerolog.Nop(), &mockLogic{}, "token")

	for path, item := range server.router.OpenAPI().Paths {
		if !strings.HasPrefix(path, "/admin/") {
			continue
		}

		for method, op := range map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PATCH": item.Patch, "PUT": item.Put, "DELETE": item.Delete} {
			if op != nil && len(op.Security) == 0 {
				t.Errorf("%s %s has no security scheme", method, path)
			}
		}
	}
}

// A desktop sharing server listens on one address, so it refuses tokens of libraries shared on another.
func TestRestrictTo(t *testing.T) {
	logic := &mockLogic{libraries: []*model.Library{
		{ID: "local", Type: model.LibraryLocal, Shared: true, Token: "local-tok", IP: "127.0.0.1", Port: 9000},
		{ID: "lan", Type: model.LibraryLocal, Shared: true, Token: "lan-tok", Port: 9001},
	}}

	server := New(zerolog.Nop(), logic, "")
	server.RestrictTo(ListenAddress(logic.libraries[1]))

	if rr := get(server, "/library/manifest?token=local-tok"); rr.Code != http.StatusUnauthorized {
		t.Fatalf("other address's token: status = %d, want 401", rr.Code)
	}

	if rr := get(server, "/library/manifest?token=lan-tok"); rr.Code != http.StatusOK {
		t.Fatalf("own address's token: status = %d, want 200 (body=%q)", rr.Code, rr.Body.String())
	}
}
