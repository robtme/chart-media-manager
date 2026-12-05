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
		platform string
		appImage string
		want     int
	}{
		{platform: "darwin", want: 2},
		{platform: "linux", want: 1},
		{platform: "linux", appImage: "/home/me/cmm.AppImage", want: 4},
		{platform: "windows", want: 3},
		{platform: "freebsd", want: -1},
	}

	for _, tt := range tests {
		t.Setenv("APPIMAGE", tt.appImage)

		if got := matchReleaseAsset(updater.CheckRequest{Platform: tt.platform}, assets); got != tt.want {
			t.Errorf("%s (APPIMAGE=%q): got %d, want %d", tt.platform, tt.appImage, got, tt.want)
		}
	}
}
