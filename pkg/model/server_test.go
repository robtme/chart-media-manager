package model

import (
	"errors"
	"testing"
)

func TestServerValidate(t *testing.T) {
	tests := []struct {
		name    string
		server  Server
		wantErr error
	}{
		{
			name:   "valid",
			server: Server{Name: "Home", URL: "http://example.com"},
		},
		{
			name:    "missing name",
			server:  Server{URL: "http://example.com"},
			wantErr: ErrServerMissingName,
		},
		{
			name:    "missing URL",
			server:  Server{Name: "Home"},
			wantErr: ErrServerMissingURL,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.server.Validate(); !errors.Is(err, tt.wantErr) {
				t.Errorf("Validate() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
