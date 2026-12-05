package http

import (
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestShareURL(t *testing.T) {
	tests := []struct {
		name    string
		want    string
		library model.Library
	}{
		{name: "IPv4 with token", library: model.Library{IP: "192.168.1.10", Port: 4000, Token: "tok"}, want: "http://192.168.1.10:4000?token=tok"},
		{name: "IPv6 is bracketed", library: model.Library{IP: "fe80::1", Port: 4000}, want: "http://[fe80::1]:4000"},
		{name: "Default port", library: model.Library{IP: "10.0.0.2"}, want: "http://10.0.0.2:3344"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShareURL(&tt.library); got != tt.want {
				t.Errorf("ShareURL = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestListenAddress(t *testing.T) {
	tests := []struct {
		name    string
		want    string
		library model.Library
	}{
		{name: "Defaults", library: model.Library{}, want: "[::]:3344"},
		{name: "IP and port", library: model.Library{IP: "10.0.0.2", Port: 4000}, want: "10.0.0.2:4000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ListenAddress(&tt.library); got != tt.want {
				t.Errorf("ListenAddress = %q, want %q", got, tt.want)
			}
		})
	}
}
