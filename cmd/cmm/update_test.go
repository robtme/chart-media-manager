package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

func TestMatchReleaseAsset(t *testing.T) {
	assets := []github.ReleaseAsset{
		{Name: "checksums.txt"},
		{Name: "chart-media-manager-v1.2.3-Linux.zip"},
		{Name: "chart-media-manager-v1.2.3-macOS.zip"},
		{Name: "chart-media-manager-v1.2.3-Windows.zip"},
		{Name: "chart-media-manager-v1.2.3-x86_64.AppImage"},
	}

	tests := []struct {
		name     string
		platform string
		appImage string
		want     int
	}{
		{name: "darwin", platform: "darwin", want: 2},
		{name: "linux", platform: "linux", want: 1},
		{name: "linux appimage", platform: "linux", appImage: "/home/me/cmm.AppImage", want: 4},
		{name: "windows", platform: "windows", want: 3},
		{name: "unsupported", platform: "freebsd", want: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("APPIMAGE", tt.appImage)

			if got := matchReleaseAsset(updater.CheckRequest{Platform: tt.platform}, assets); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
