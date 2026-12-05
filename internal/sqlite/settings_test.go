package sqlite

import (
	"errors"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestFindSetting(t *testing.T) {
	tests := []struct {
		name      string
		key       string
		wantValue string
		wantErr   error
	}{
		{name: "saved", key: "theme", wantValue: "dark"},
		{name: "never saved", key: "missing", wantErr: model.ErrNoResult},
	}

	ctx := t.Context()
	db := MustOpenDB(t)

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.UpdateSetting(ctx, "theme", "dark")
	}); err != nil {
		t.Fatal(err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				value, err := tx.FindSetting(ctx, tt.key)
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("FindSetting() error = %v, want %v", err, tt.wantErr)
				}

				if value != tt.wantValue {
					t.Errorf("FindSetting() = %q, want %q", value, tt.wantValue)
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUpdateSetting(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   string
	}{
		{name: "inserts", values: []string{"a"}, want: "a"},
		{name: "overwrites", values: []string{"a", "b"}, want: "b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			db := MustOpenDB(t)

			if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				for _, value := range tt.values {
					if err := tx.UpdateSetting(ctx, "key", value); err != nil {
						return err
					}
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}

			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				if value, err := tx.FindSetting(ctx, "key"); err != nil || value != tt.want {
					t.Errorf("FindSetting() = %q, %v, want %q", value, err, tt.want)
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
