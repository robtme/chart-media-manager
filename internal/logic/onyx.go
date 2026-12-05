package logic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/chart-media-manager/pkg/onyx"
)

// GetOnyxStatus returns the state of the Onyx install CMM manages.
func (s *Service) GetOnyxStatus() model.OnyxStatus {
	s.onyxMu.Lock()
	defer s.onyxMu.Unlock()

	return s.onyxState
}

// StartOnyxInstall makes Onyx ready in the background, installing the pinned release when it's missing
// or older; it's also how a failed install is retried. onChange, when not nil, hears every status
// change from then on, including installs a conversion starts.
func (s *Service) StartOnyxInstall(onChange func(model.OnyxStatus)) {
	if onChange != nil {
		s.onyxMu.Lock()
		s.onOnyx = onChange
		s.onyxMu.Unlock()
	}

	s.background.Go(func() {
		if _, err := s.installOnyx(s.ctx); err != nil && !errors.Is(err, context.Canceled) {
			s.logger.Warn().Err(err).Msg("Onyx isn't fully available")
		}
	})
}

// ensureOnyx returns CMM_ONYX_PATH when set (the Docker image bakes Onyx in), otherwise the pinned
// release under the config dir, installed when missing or older.
func (s *Service) ensureOnyx(ctx context.Context) (string, error) {
	if path := os.Getenv("CMM_ONYX_PATH"); path != "" {
		return path, nil
	}

	configDir, err := ConfigDir()
	if err != nil {
		return "", err
	}

	dir := filepath.Join(configDir, "onyx")
	if path, current := onyx.Installed(dir); current {
		return path, nil
	}

	s.logger.Info().Str("version", onyx.Version).Msg("Installing Onyx")

	path, err := onyx.Install(ctx, s.httpClient, dir)
	if err == nil {
		s.logger.Info().Str("path", path).Msg("Onyx installed")

		return path, nil
	}

	// A failed download leaves the older copy in place, and it converts better than nothing.
	if older, _ := onyx.Installed(dir); older != "" {
		return older, fmt.Errorf("update onyx to %s (using the installed copy): %w", onyx.Version, err)
	}

	return "", fmt.Errorf("install onyx %s: %w", onyx.Version, err)
}

// installOnyx runs ensureOnyx, one install at a time, recording the outcome. It returns a path even with
// an error when an update failed but the older copy still works.
func (s *Service) installOnyx(ctx context.Context) (string, error) {
	s.onyxInstallMu.Lock()
	defer s.onyxInstallMu.Unlock()

	s.setOnyxStatus(model.OnyxStatus{Version: onyx.Version, Path: s.GetOnyxStatus().Path, Installing: true})

	path, err := s.ensureOnyx(ctx)

	status := model.OnyxStatus{Version: onyx.Version, Path: path}
	if err != nil {
		status.Error = err.Error()
	}

	s.setOnyxStatus(status)

	return path, err
}

// onyxPath returns a usable Onyx, installing it first when there's none yet (a CLI import, or one that
// arrives before the startup install finishes).
func (s *Service) onyxPath(ctx context.Context) (string, error) {
	if path := s.GetOnyxStatus().Path; path != "" {
		return path, nil
	}

	return s.installOnyx(ctx)
}

// setOnyxStatus records the Onyx status and tells the listener.
func (s *Service) setOnyxStatus(status model.OnyxStatus) {
	s.onyxMu.Lock()
	s.onyxState = status
	onChange := s.onOnyx
	s.onyxMu.Unlock()

	if onChange != nil {
		onChange(status)
	}
}
