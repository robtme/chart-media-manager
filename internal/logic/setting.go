package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

// Settings keys, which are also the settings' JSON names.
const (
	settingsKeyAutoPaginate          = "autoPaginateThreshold"
	settingsKeyCharterRankings       = "charterRankings"
	settingsKeyDeleteCrowd           = "deleteCrowdFiles"
	settingsKeyDeleteVideo           = "deleteVideoFiles"
	settingsKeyFolderPattern         = "folderOrganizationPattern"
	settingsKeyGenerateDifficulties  = "generateDifficulties"
	settingsKeyIconRankings          = "iconRankings"
	settingsKeyIdenticalNotesIgnored = "identicalNotesIgnored"
	settingsKeyLogLevel              = "logLevel"
	settingsKeyMaxConcurrency        = "maxDownloadConcurrency"
	settingsKeyMinBitrates           = "minBitrates"
	settingsKeyMinRequirements       = "minRequirements"
	settingsKeyOrganizeAutomatically = "organizeAutomatically"
	SettingsKeyServerToken           = "serverToken"
	settingsKeyShrinkAlbumArt        = "shrinkAlbumArt"
	settingsKeyTheme                 = "theme"
)

// ExportSettings writes the settings as JSON. The admin token is left out: anyone given the file could use
// it against this machine's server.
func (s *Service) ExportSettings(ctx context.Context, path string) error {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return fmt.Errorf("get settings: %w", err)
	}

	settings.ServerToken = ""

	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}

	if err = os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}

// GetSettings loads the saved settings over the defaults. A key never saved keeps its default;
// any other read error is returned rather than masked, so a later save can't overwrite real settings
// with defaults.
func (s *Service) GetSettings(ctx context.Context) (*model.Settings, error) {
	settings := model.DefaultSettings()

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) error {
		for key, field := range settingFields(&settings) {
			value, err := tx.FindSetting(ctx, key)
			if errors.Is(err, model.ErrNoResult) {
				continue
			}

			if err != nil {
				return fmt.Errorf("get setting %s: %w", key, err)
			}

			if err = decodeSetting(value, field); err != nil {
				s.logger.Warn().Err(err).Str("key", key).Msg("Ignoring unreadable setting")
			}
		}

		return nil
	}); err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}

	return &settings, nil
}

// ImportSettings applies the settings in a JSON export. Keys missing from the file (an older or
// partial export) keep their current values, and keys match case-insensitively as encoding/json does,
// so differently cased keys still apply. The admin token is never imported: it would hand the
// file's author access to this machine's server.
func (s *Service) ImportSettings(ctx context.Context, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	var raw map[string]json.RawMessage
	if err = json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("unmarshal settings: %w", err)
	}

	values := make(map[string]json.RawMessage, len(raw))
	for key, value := range raw {
		values[strings.ToLower(key)] = value
	}

	updated := *s.settings.Load()

	for key, field := range settingFields(&updated) {
		value, ok := values[strings.ToLower(key)]
		if !ok || key == SettingsKeyServerToken {
			continue
		}

		if err = decodeJSONField(value, field); err != nil {
			return fmt.Errorf("decode %s: %w", key, err)
		}
	}

	if err = s.UpdateSettings(ctx, &updated); err != nil {
		return fmt.Errorf("update settings: %w", err)
	}

	return nil
}

// ResetSettings puts every setting back to its default, except the admin token, which would lock out
// whoever administers this instance.
func (s *Service) ResetSettings(ctx context.Context) error {
	settings := model.DefaultSettings()
	settings.ServerToken = s.settings.Load().ServerToken

	return s.UpdateSettings(ctx, &settings)
}

// SetSetting changes one setting from its text form: strings as-is, everything else as JSON (true,
// 300, {"rb3": 5}).
func (s *Service) SetSetting(ctx context.Context, key string, value string) error {
	updated := *s.settings.Load()

	field, ok := settingFields(&updated)[key]
	if !ok {
		return fmt.Errorf("%w: %s", errUnknownSetting, key)
	}

	if err := decodeSetting(value, field); err != nil {
		return fmt.Errorf("parse %s: %w", key, err)
	}

	if err := s.UpdateSettings(ctx, &updated); err != nil {
		return fmt.Errorf("update settings: %w", err)
	}

	return nil
}

// UpdateSettings saves every setting and makes them current.
func (s *Service) UpdateSettings(ctx context.Context, settings *model.Settings) error {
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		for key, field := range settingFields(settings) {
			value, err := encodeSetting(field)
			if err != nil {
				return fmt.Errorf("encode setting %s: %w", key, err)
			}

			if err = tx.UpdateSetting(ctx, key, value); err != nil {
				return fmt.Errorf("update setting %s: %w", key, err)
			}
		}

		return nil
	}); err != nil {
		return fmt.Errorf("update settings: %w", err)
	}

	// Applied only after commit, so a failed save never leaves the app on unsaved values.
	s.applySettings(settings)

	return nil
}

// applySettings makes settings current and sets the global log level. It never reassigns a logger, so
// goroutines already logging never race a reassignment.
func (s *Service) applySettings(settings *model.Settings) {
	applied := *settings
	s.settings.Store(&applied)

	level, err := zerolog.ParseLevel(settings.LogLevel)
	if err != nil || settings.LogLevel == "" {
		level = zerolog.WarnLevel
	}

	zerolog.SetGlobalLevel(level)
}

// decodeJSONField decodes JSON data into a fresh value and stores it in field, so a map replaces the
// current one instead of merging with it.
func decodeJSONField(data []byte, field any) error {
	dst := reflect.ValueOf(field).Elem()
	fresh := reflect.New(dst.Type())

	if err := json.Unmarshal(data, fresh.Interface()); err != nil {
		return fmt.Errorf("decode: %w", err)
	}

	dst.Set(fresh.Elem())

	return nil
}

// decodeSetting stores a persisted value into field. Non-string values decode into a fresh value,
// since decoding JSON into an existing map merges with the defaults instead of replacing them.
func decodeSetting(value string, field any) error {
	if str, ok := field.(*string); ok {
		*str = value

		return nil
	}

	return decodeJSONField([]byte(value), field)
}

// encodeSetting returns field's persisted form: strings raw, everything else as JSON.
func encodeSetting(field any) (string, error) {
	if str, ok := field.(*string); ok {
		return *str, nil
	}

	data, err := json.Marshal(field)
	if err != nil {
		return "", fmt.Errorf("encode: %w", err)
	}

	return string(data), nil
}

// settingFields maps each settings key (also its JSON name) to its field in settings. Strings are
// stored raw; every other field as JSON, which for bools is the "true"/"false" the rows already hold.
func settingFields(settings *model.Settings) map[string]any {
	return map[string]any{
		settingsKeyAutoPaginate:          &settings.AutoPaginateThreshold,
		settingsKeyCharterRankings:       &settings.CharterRankings,
		settingsKeyDeleteCrowd:           &settings.DeleteCrowdFiles,
		settingsKeyDeleteVideo:           &settings.DeleteVideoFiles,
		settingsKeyFolderPattern:         &settings.FolderOrganizationPattern,
		settingsKeyGenerateDifficulties:  &settings.GenerateDifficulties,
		settingsKeyIconRankings:          &settings.IconRankings,
		settingsKeyIdenticalNotesIgnored: &settings.IdenticalNotesIgnored,
		settingsKeyLogLevel:              &settings.LogLevel,
		settingsKeyMaxConcurrency:        &settings.MaxDownloadConcurrency,
		settingsKeyMinBitrates:           &settings.MinBitrates,
		settingsKeyMinRequirements:       &settings.MinRequirements,
		settingsKeyOrganizeAutomatically: &settings.OrganizeAutomatically,
		SettingsKeyServerToken:           &settings.ServerToken,
		settingsKeyShrinkAlbumArt:        &settings.ShrinkAlbumArt,
		settingsKeyTheme:                 &settings.Theme,
	}
}
