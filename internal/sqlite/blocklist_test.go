package sqlite

import (
	"testing"
	"time"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestCreateBlocklistEntry(t *testing.T) {
	tests := []struct {
		name       string
		existing   *model.BlocklistEntry
		entry      model.BlocklistEntry
		wantReason string
	}{
		{
			name:       "new entry",
			entry:      model.BlocklistEntry{Key: "a|b|c", Reason: "broken"},
			wantReason: "broken",
		},
		{
			name:       "listed key takes the new reason",
			existing:   &model.BlocklistEntry{Key: "a|b|c", Reason: "old", CreatedAt: time.Unix(100, 0)},
			entry:      model.BlocklistEntry{Key: "a|b|c", Reason: "new", CreatedAt: time.Unix(200, 0)},
			wantReason: "new",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			db := MustOpenDB(t)

			if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				if tt.existing != nil {
					if err := tx.CreateBlocklistEntry(ctx, tt.existing); err != nil {
						return err
					}
				}

				return tx.CreateBlocklistEntry(ctx, &tt.entry)
			}); err != nil {
				t.Fatal(err)
			}

			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				entries, err := tx.FindBlocklist(ctx)
				if err != nil {
					return err
				}

				if len(entries) != 1 || entries[0].Reason != tt.wantReason {
					t.Errorf("FindBlocklist() = %+v, want one entry with reason %q", entries, tt.wantReason)
				}

				if tt.existing != nil && !entries[0].CreatedAt.Equal(tt.existing.CreatedAt) {
					t.Errorf("CreatedAt = %v, want the original %v", entries[0].CreatedAt, tt.existing.CreatedAt)
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeleteBlocklistEntry(t *testing.T) {
	tests := []struct {
		name      string
		key       string
		wantCount int
	}{
		{name: "listed key", key: "a|b|c", wantCount: 0},
		{name: "unlisted key is a no-op", key: "x|y|z", wantCount: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			db := MustOpenDB(t)

			if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				if err := tx.CreateBlocklistEntry(ctx, &model.BlocklistEntry{Key: "a|b|c", Reason: "broken"}); err != nil {
					return err
				}

				return tx.DeleteBlocklistEntry(ctx, tt.key)
			}); err != nil {
				t.Fatal(err)
			}

			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				entries, err := tx.FindBlocklist(ctx)
				if err != nil {
					return err
				}

				if len(entries) != tt.wantCount {
					t.Errorf("FindBlocklist() has %d entries, want %d", len(entries), tt.wantCount)
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFindBlocklist(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		for key, at := range map[string]int64{"old": 100, "new": 200} {
			if err := tx.CreateBlocklistEntry(ctx, &model.BlocklistEntry{Key: key, Reason: "broken", CreatedAt: time.Unix(at, 0)}); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
		entries, err := tx.FindBlocklist(ctx)
		if err != nil {
			return err
		}

		if len(entries) != 2 || entries[0].Key != "new" {
			t.Errorf("FindBlocklist() = %+v, want newest first", entries)
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
