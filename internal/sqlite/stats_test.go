package sqlite

import (
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
)

func TestFindSongStats(t *testing.T) {
	tests := []struct {
		name         string
		archived     []bool
		wantArchived int
		wantActive   int
	}{
		{name: "empty"},
		{name: "archived songs are counted apart", archived: []bool{false, true, true}, wantArchived: 2, wantActive: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			db := MustOpenDB(t)
			library := createTestLibrary(t, db)

			if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				for i, archived := range tt.archived {
					song := getDefaultSong(library.ID)
					song.Directory += string(rune('a' + i))
					song.Archived = archived

					if err := tx.CreateSong(ctx, song); err != nil {
						return err
					}
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}

			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				stats, err := tx.FindSongStats(ctx)
				if err != nil {
					return err
				}

				if stats.ArchivedSongs != tt.wantArchived || stats.SongsByLibrary[library.ID] != tt.wantActive {
					t.Errorf("FindSongStats() = %d archived, %d active, want %d and %d", stats.ArchivedSongs, stats.SongsByLibrary[library.ID], tt.wantArchived, tt.wantActive)
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
