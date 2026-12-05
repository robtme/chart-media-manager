package sqlite

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// getDefaultSong returns a valid song in the given library for use in tests.
func getDefaultSong(libraryID string) *model.Song {
	return &model.Song{
		LibraryID:      libraryID,
		Directory:      "Artist - Song",
		Artist:         "Artist",
		Name:           "Song",
		Album:          "Album",
		Genre:          "Rock",
		Year:           "2020",
		Icon:           "gh3",
		Charter:        "Charter",
		RawInstruments: `{"Single":["Expert"]}`,
	}
}

func TestCreateSong(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	library := createTestLibrary(t, db)

	tests := []struct {
		name    string
		song    *model.Song
		wantErr bool
	}{
		{name: "Valid", song: getDefaultSong(library.ID), wantErr: false},
		{
			name:    "MissingLibraryID",
			song:    func() *model.Song { s := getDefaultSong(library.ID); s.LibraryID = ""; return s }(),
			wantErr: true,
		},
		{
			name:    "MissingDirectory",
			song:    func() *model.Song { s := getDefaultSong(library.ID); s.Directory = ""; return s }(),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				err := tx.CreateSong(ctx, tt.song)
				if (err != nil) != tt.wantErr {
					return fmt.Errorf("CreateSong() error = %w, wantErr %v", err, tt.wantErr)
				}

				if err == nil {
					if tt.song.ID == "" {
						return errors.New("CreateSong() did not populate ID")
					}

					var found *model.Song
					found, err = tx.FindSongByID(ctx, tt.song.ID)
					if err != nil {
						return fmt.Errorf("FindSongByID() error = %w", err)
					}

					// Instruments (map) and MoveReason are derived/transient and not persisted directly.
					if diff := cmp.Diff(tt.song, found, cmpopts.IgnoreFields(model.Song{}, "Instruments", "MoveReason")); diff != "" {
						return fmt.Errorf("song mismatch (-want +got):\n%s", diff)
					}
				}

				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeleteSong(t *testing.T) {
	db := MustOpenDB(t)
	ctx := t.Context()

	// Writes against an ID that doesn't exist must say so, or callers report success and cache a phantom.
	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.DeleteSong(ctx, "does-not-exist")
	}); !errors.Is(err, model.ErrNoResult) {
		t.Errorf("DeleteSong on a missing row: err = %v, want ErrNoResult", err)
	}
}

func TestFindRecentSongs(t *testing.T) {
	tests := []struct {
		name    string
		added   []time.Time
		archive bool
		limit   int
		want    int
	}{
		{name: "undated songs are left out", added: []time.Time{{}, time.Unix(100, 0)}, limit: 10, want: 1},
		{name: "archived songs are left out", added: []time.Time{time.Unix(100, 0)}, archive: true, limit: 10, want: 0},
		{name: "limit applies", added: []time.Time{time.Unix(100, 0), time.Unix(200, 0)}, limit: 1, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			db := MustOpenDB(t)
			library := createTestLibrary(t, db)

			if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
				for i, at := range tt.added {
					song := getDefaultSong(library.ID)
					song.Directory = fmt.Sprintf("song-%d", i)
					song.AddedAt = at
					song.Archived = tt.archive

					if err := tx.CreateSong(ctx, song); err != nil {
						return err
					}
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}

			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				songs, err := tx.FindRecentSongs(ctx, tt.limit)
				if err != nil {
					return err
				}

				if len(songs) != tt.want {
					t.Errorf("FindRecentSongs() returned %d songs, want %d", len(songs), tt.want)
				}

				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFindSongByDirectory(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	library := createTestLibrary(t, db)
	song := getDefaultSong(library.ID)

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateSong(ctx, song)
	}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		libraryID string
		directory string
		wantErr   error
	}{
		{name: "Found", libraryID: library.ID, directory: song.Directory},
		{name: "OtherDirectory", libraryID: library.ID, directory: "elsewhere", wantErr: model.ErrNoResult},
		{name: "OtherLibrary", libraryID: "other", directory: song.Directory, wantErr: model.ErrNoResult},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				found, err := tx.FindSongByDirectory(ctx, tt.libraryID, tt.directory)
				if !errors.Is(err, tt.wantErr) {
					return fmt.Errorf("FindSongByDirectory() error = %w, wantErr %t", err, tt.wantErr != nil)
				}

				if err == nil && found.ID != song.ID {
					return fmt.Errorf("FindSongByDirectory() ID = %s, want %s", found.ID, song.ID)
				}

				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestFindSongByID(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	library := createTestLibrary(t, db)
	song := getDefaultSong(library.ID)

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.CreateSong(ctx, song)
	}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		id      string
		wantErr bool
	}{
		{name: "Found", id: song.ID},
		{name: "NotFound", id: "does-not-exist", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				if _, err := tx.FindSongByID(ctx, tt.id); (err != nil) != tt.wantErr {
					return fmt.Errorf("FindSongByID() error = %w, wantErr %v", err, tt.wantErr)
				}

				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestFindSongsByLibraryID(t *testing.T) {
	ctx := t.Context()
	db := MustOpenDB(t)
	library := createTestLibrary(t, db)

	songs := []*model.Song{
		{LibraryID: library.ID, Directory: "d1", Artist: "Metallica", Name: "One", Icon: "gh3", RawInstruments: `{"Single":["Expert"]}`},
		{LibraryID: library.ID, Directory: "d2", Artist: "Metallica", Name: "Battery", Icon: "rb3", RawInstruments: `{"Drums":["Expert"]}`},
		{LibraryID: library.ID, Directory: "d3", Artist: "Nirvana", Name: "Lithium", Icon: "gh3", Archived: true, RawInstruments: `{"Single":["Hard"]}`},
	}

	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		for _, s := range songs {
			if err := tx.CreateSong(ctx, s); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		archived  *bool
		name      string
		wantCount int
	}{
		{name: "All", archived: nil, wantCount: 3},
		{name: "Archived", archived: new(true), wantCount: 1},
		{name: "Active", archived: new(false), wantCount: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := db.CommitRead(ctx, func(tx domain.ReadTX) error {
				found, err := tx.FindSongsByLibraryID(ctx, library.ID, tt.archived)
				if err != nil {
					return err
				}

				if len(found) != tt.wantCount {
					return fmt.Errorf("FindSongsByLibraryID() got %d, want %d", len(found), tt.wantCount)
				}

				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestUpdateSong(t *testing.T) {
	db := MustOpenDB(t)
	ctx := t.Context()
	library := createTestLibrary(t, db)

	missingSong := getDefaultSong(library.ID)
	missingSong.ID = "does-not-exist"

	// Writes against an ID that doesn't exist must say so, or callers report success and cache a phantom.
	if err := db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.UpdateSong(ctx, missingSong)
	}); !errors.Is(err, model.ErrNoResult) {
		t.Errorf("UpdateSong on a missing row: err = %v, want ErrNoResult", err)
	}
}

func TestTimeOrZero(t *testing.T) {
	tests := []struct {
		name string
		unix int64
		want time.Time
	}{
		{name: "unset", unix: 0},
		{name: "negative", unix: -5},
		{name: "set", unix: 100, want: time.Unix(100, 0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := timeOrZero(tt.unix); !got.Equal(tt.want) {
				t.Errorf("timeOrZero(%d) = %v, want %v", tt.unix, got, tt.want)
			}
		})
	}
}
