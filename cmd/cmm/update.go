package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

var (
	// errUpdatesUnavailable is returned in dev builds, which have no release to compare against.
	errUpdatesUnavailable = errors.New("updates are only available in release builds")

	// releaseAssetSuffixes maps GOOS to the suffix of its zip on a GitHub release (see app-build.yml).
	releaseAssetSuffixes = map[string]string{"darwin": "-macos.zip", "linux": "-linux.zip", "windows": "-windows.zip"}

	// releaseVersion matches release tags, as app-build.yml validates them. Dev builds (vDEV) skip the
	// updater, which would otherwise always see them as outdated.
	releaseVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$`)
)

// CheckForUpdates opens the update window, which downloads a newer release and offers to restart into
// it. It runs on the app context: the flow outlives this call, whose context ends when it returns.
func (a *App) CheckForUpdates() error {
	state := a.wails.Updater.State()
	if state == updater.StateUnconfigured {
		return errUpdatesUnavailable
	}

	// Starting over would close the running session and discard its download; its window is open.
	if slices.Contains([]updater.State{updater.StateChecking, updater.StateDownloading, updater.StateVerifying, updater.StateInstalling}, state) {
		return nil
	}

	go func() {
		// The window shows any failure itself.
		if err := a.wails.Updater.CheckAndInstall(a.ctx); err != nil {
			a.logger.Warn().Err(err).Msg("Update check failed")
		}
	}()

	return nil
}

// UpdateAvailable returns the newer release's version, or "" when up to date or in a dev build.
func (a *App) UpdateAvailable(ctx context.Context) (string, error) {
	if a.wails.Updater.State() == updater.StateUnconfigured {
		return "", nil
	}

	release, err := a.wails.Updater.Check(ctx)
	if err != nil || release == nil {
		return "", err //nolint:wrapcheck // Shown to the user as is.
	}

	return release.Version, nil
}

// initUpdater points the Wails updater at this repo's GitHub releases, verified by checksums.txt.
func (a *App) initUpdater(version string) error {
	if !releaseVersion.MatchString(version) {
		return nil
	}

	provider, err := github.New(github.Config{
		Repository:    "robtme/chart-media-manager",
		ChecksumAsset: "checksums.txt",
		AssetMatcher:  matchReleaseAsset,
	})
	if err != nil {
		return fmt.Errorf("create update provider: %w", err)
	}

	// The update window prefixes its own "v", so the version is passed without the tag's.
	err = a.wails.Updater.Init(updater.Config{
		CurrentVersion: strings.TrimPrefix(version, "v"),
		Providers:      []updater.Provider{provider},
		Window:         &updater.BuiltinWindow{Options: updater.WindowOptions{DisableResize: true}},
	})
	if err != nil {
		return fmt.Errorf("init updater: %w", err)
	}

	return nil
}

// matchReleaseAsset picks the AppImage when running as one (the updater swaps that file), otherwise
// this OS's zip. Releases are amd64-only on Linux/Windows and universal on macOS, so arch is ignored.
func matchReleaseAsset(req updater.CheckRequest, assets []github.ReleaseAsset) int {
	suffix := releaseAssetSuffixes[req.Platform]
	if os.Getenv("APPIMAGE") != "" {
		suffix = ".appimage"
	}

	for i, asset := range assets {
		if suffix != "" && strings.HasSuffix(strings.ToLower(asset.Name), suffix) {
			return i
		}
	}

	return -1
}
