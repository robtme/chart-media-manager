package logic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

type failingDB struct{ domain.Database }

func (failingDB) CommitRead(context.Context, func(domain.ReadTX) error) error {
	return errors.New("disk I/O error")
}

func TestGetSettings(t *testing.T) {
	t.Run("fresh settings enable the bitrate gate", func(t *testing.T) {
		s, _ := newTestService(t)

		settings, err := s.GetSettings(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		if settings.MinBitrates["mp3"] != 128 {
			t.Fatalf("fresh minBitrates = %v, want the gate on", settings.MinBitrates)
		}
	})

	// A failed read mustn't fall back to defaults, which the next save would write over the real settings.
	t.Run("read errors are reported", func(t *testing.T) {
		s := &Service{db: failingDB{}}

		if _, err := s.GetSettings(context.Background()); err == nil {
			t.Fatal("GetSettings hid a database error")
		}
	})
}

// TestSetSetting covers camelCase keys, which a lowercased lookup would only match for theme.
func TestSetSetting(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	for key, value := range map[string]string{
		settingsKeyAutoPaginate:   "300",
		settingsKeyDeleteVideo:    "true",
		settingsKeyFolderPattern:  "{artist} - {name}",
		settingsKeyIconRankings:   `{"rb3": 5}`,
		settingsKeyMaxConcurrency: "2",
	} {
		if err := s.SetSetting(ctx, key, value); err != nil {
			t.Fatalf("SetSetting(%s): %v", key, err)
		}
	}

	settings, err := s.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if settings.AutoPaginateThreshold != 300 || !settings.DeleteVideoFiles || settings.FolderOrganizationPattern != "{artist} - {name}" ||
		len(settings.IconRankings) != 1 || settings.IconRankings["rb3"] != 5 || settings.MaxDownloadConcurrency != 2 {
		t.Fatalf("settings not persisted: %+v", settings)
	}

	if err = s.SetSetting(ctx, "nope", "1"); !errors.Is(err, errUnknownSetting) {
		t.Fatalf("unknown key: err = %v", err)
	}

	// The CLI's `settings set logLevel` applies the level as well as saving it.
	t.Cleanup(func() { zerolog.SetGlobalLevel(zerolog.InfoLevel) })

	if err = s.SetSetting(ctx, settingsKeyLogLevel, "debug"); err != nil || zerolog.GlobalLevel() != zerolog.DebugLevel {
		t.Fatalf("log level = %s (err %v), want debug applied", zerolog.GlobalLevel(), err)
	}
}

// An older or partial export keeps every field it doesn't mention.
func TestImportSettings(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	if err := s.SetSetting(ctx, settingsKeyCharterRankings, `{"harmonix": 9}`); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "settings.json")
	if err := s.SetSetting(ctx, SettingsKeyServerToken, "mine"); err != nil {
		t.Fatal(err)
	}

	// "Theme" checks keys match case-insensitively, as encoding/json does.
	if err := os.WriteFile(path, []byte(`{"Theme": "dark", "iconRankings": {"gh3": 1}, "serverToken": "theirs"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := s.ImportSettings(ctx, path); err != nil {
		t.Fatal(err)
	}

	settings, err := s.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if settings.Theme != "dark" || settings.CharterRankings["harmonix"] != 9 || settings.AutoPaginateThreshold == 0 {
		t.Fatalf("import dropped fields it didn't mention: %+v", settings)
	}

	if len(settings.IconRankings) != 1 || settings.IconRankings["gh3"] != 1 {
		t.Fatalf("imported map merged with the old one: %v", settings.IconRankings)
	}

	if settings.ServerToken != "mine" {
		t.Fatalf("serverToken = %q, want the token kept", settings.ServerToken)
	}

	if err = s.ExportSettings(ctx, path); err != nil {
		t.Fatal(err)
	}

	if exported, _ := os.ReadFile(path); strings.Contains(string(exported), "mine") {
		t.Fatalf("export leaked the admin token: %s", exported)
	}
}

// Every JSON field of Settings, including the embedded cleanup rules, needs a settingFields entry or it is never saved.
func TestSettingFields(t *testing.T) {
	fields := settingFields(&model.Settings{})

	var check func(typ reflect.Type)

	check = func(typ reflect.Type) {
		for field := range typ.Fields() {
			if field.Anonymous {
				check(field.Type)

				continue
			}

			key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if _, ok := fields[key]; !ok {
				t.Errorf("settings field %s (json %q) has no settingFields entry", field.Name, key)
			}
		}
	}

	check(reflect.TypeFor[model.Settings]())
}
