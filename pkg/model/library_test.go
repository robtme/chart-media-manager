package model

import (
	"errors"
	"testing"
)

func TestLibraryValidate(t *testing.T) {
	tests := []struct {
		name    string
		library Library
		wantErr error
	}{
		{
			name:    "valid local",
			library: Library{Name: "Lib", Type: LibraryLocal, Path: "/tmp/lib"},
		},
		{
			name:    "valid remote",
			library: Library{Name: "Lib", Type: LibraryRemote, URL: "http://example.com"},
		},
		{
			name:    "valid server",
			library: Library{Name: "Lib", Type: LibraryServer, ServerID: "srv", ServerLibraryID: "lib"},
		},
		{
			name:    "missing name",
			library: Library{Type: LibraryLocal, Path: "/tmp/lib"},
			wantErr: ErrLibraryMissingName,
		},
		{
			name:    "local missing path",
			library: Library{Name: "Lib", Type: LibraryLocal},
			wantErr: ErrLibraryMissingPath,
		},
		{
			name:    "remote missing URL",
			library: Library{Name: "Lib", Type: LibraryRemote},
			wantErr: ErrLibraryMissingURL,
		},
		{
			name:    "server missing its library",
			library: Library{Name: "Lib", Type: LibraryServer, ServerID: "srv"},
			wantErr: ErrLibraryMissingServer,
		},
		{
			name:    "invalid type",
			library: Library{Name: "Lib", Type: "nonsense", Path: "/tmp/lib"},
			wantErr: ErrLibraryInvalidType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.library.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestLibraryServed(t *testing.T) {
	tests := []struct {
		name    string
		library Library
		want    bool
	}{
		{name: "shared local", library: Library{Type: LibraryLocal, Shared: true}, want: true},
		{name: "unshared local", library: Library{Type: LibraryLocal}},
		{name: "shared server library", library: Library{Type: LibraryServer, Shared: true}},
		{name: "shared remote", library: Library{Type: LibraryRemote, Shared: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.library.Served(); got != tt.want {
				t.Errorf("Served() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLibraryWithCapabilities(t *testing.T) {
	tests := []struct {
		name    string
		library Library
		want    LibraryCapabilities
	}{
		{
			name:    "Local",
			library: Library{Type: LibraryLocal, Path: "/tmp/lib"},
			want:    LibraryCapabilities{AddSongs: true, Archive: true, Cleanup: true, DeleteSongs: true, EditSongs: true, Organize: true, Share: true},
		},
		{
			name:    "RemoteWithoutFolder",
			library: Library{Type: LibraryRemote},
			want:    LibraryCapabilities{Sync: true},
		},
		{
			name:    "RemoteWithFolder",
			library: Library{Type: LibraryRemote, Path: "/tmp/lib"},
			want:    LibraryCapabilities{Download: true, Organize: true, Sync: true},
		},
		{
			name:    "ServerWithoutFolder",
			library: Library{Type: LibraryServer},
			want:    LibraryCapabilities{AddSongs: true, Archive: true, Cleanup: true, DeleteSongs: true, EditSongs: true, Sync: true},
		},
		{
			name:    "ServerWithFolder",
			library: Library{Type: LibraryServer, Path: "/tmp/lib"},
			want:    LibraryCapabilities{AddSongs: true, Archive: true, Cleanup: true, DeleteSongs: true, Download: true, EditSongs: true, Organize: true, Sync: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.library.WithCapabilities().Capabilities; got != tt.want {
				t.Errorf("WithCapabilities() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
