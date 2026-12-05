package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/litex"
)

// songColumns lists the songs table's columns in the order scanSong reads them.
const songColumns = "id, libraryID, directory, artist, name, album, genre, year, icon, charter, hasNotesChart, hasNotesMid, hasValidDifficulty, instruments, allowlisted, archived, audioCodec, audioBitrate, addedAt, generated, downloadURL, downloadHash, downloadSource, chartHash"

// CreateSong inserts a song, generating its ID (a UUIDv7) unless one is set.
func (w *WriteTX) CreateSong(ctx context.Context, song *model.Song) error {
	if song.ID == "" {
		song.ID = uuid.NewV7().String()
	}

	if err := song.Validate(); err != nil {
		return fmt.Errorf("validate song: %w", err)
	}

	if _, err := w.Exec(
		ctx,
		`INSERT INTO songs (`+songColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		song.ID,
		song.LibraryID,
		song.Directory,
		song.Artist,
		song.Name,
		song.Album,
		song.Genre,
		song.Year,
		song.Icon,
		song.Charter,
		song.HasNotesChart,
		song.HasNotesMid,
		song.HasValidDifficulty,
		song.RawInstruments,
		song.Allowlisted,
		song.Archived,
		song.AudioCodec,
		song.AudioBitrate,
		unixOrZero(song.AddedAt),
		strings.Join(song.Generated, ","),
		song.DownloadURL,
		song.DownloadHash,
		song.DownloadSource,
		song.ChartHash,
	); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// DeleteSong deletes a song, or returns model.ErrNoResult when it doesn't exist.
func (w *WriteTX) DeleteSong(ctx context.Context, id string) error {
	if _, err := w.FindSongByID(ctx, id); err != nil {
		return fmt.Errorf("find: %w", err)
	}

	if _, err := w.Exec(ctx, `DELETE FROM songs WHERE id = ?`, id); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// DeleteSongsByLibraryID deletes every song in a library.
func (w *WriteTX) DeleteSongsByLibraryID(ctx context.Context, libraryID string) error {
	if _, err := w.Exec(ctx, `DELETE FROM songs WHERE libraryID = ?`, libraryID); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// FindRecentSongs finds the most recently added active songs, newest first. Songs not yet dated are
// left out.
func (r *ReadTX) FindRecentSongs(ctx context.Context, limit int) ([]*model.Song, error) {
	stmt, args, err := litex.BuildQuery("songs", "id",
		songColumns,
		&litex.Filter{Limit: limit, OrderBy: "addedAt"},
		func(where []string, args []any) ([]string, []any) {
			where, args = append(where, litex.Where("archived", litex.OpExact)), append(args, false)

			return append(where, litex.Where("addedAt", ">")), append(args, 0)
		})
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}

	songs := make([]*model.Song, 0, limit)

	if err = r.Find(ctx, stmt, args, func(rows *sql.Rows) error {
		return scanSong(rows, &songs)
	}); err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}

	return songs, nil
}

// FindSongByDirectory finds the song stored at a library's directory (as stored, relative to its root),
// or returns model.ErrNoResult.
func (r *ReadTX) FindSongByDirectory(ctx context.Context, libraryID string, directory string) (*model.Song, error) {
	stmt, args, err := litex.BuildQuery("songs", "id",
		songColumns,
		&litex.Filter{Limit: 1},
		func(where []string, args []any) ([]string, []any) {
			where, args = append(where, litex.Where("libraryID", litex.OpExact)), append(args, libraryID)

			return append(where, litex.Where("directory", litex.OpExact)), append(args, directory)
		})
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}

	songs := make([]*model.Song, 0)

	if err = r.Find(ctx, stmt, args, func(rows *sql.Rows) error {
		return scanSong(rows, &songs)
	}); err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}

	if len(songs) == 0 {
		return nil, model.ErrNoResult
	}

	return songs[0], nil
}

// FindSongByID finds a song, or returns model.ErrNoResult.
func (r *ReadTX) FindSongByID(ctx context.Context, id string) (*model.Song, error) {
	if id == "" {
		return nil, model.ErrMissingID
	}

	stmt, args, err := litex.BuildQuery("songs", "id",
		songColumns,
		&litex.Filter{Limit: 1},
		func(where []string, args []any) ([]string, []any) {
			return append(where, litex.Where("id", litex.OpExact)), append(args, id)
		})
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}

	songs := make([]*model.Song, 0)

	if err = r.Find(ctx, stmt, args, func(rows *sql.Rows) error {
		return scanSong(rows, &songs)
	}); err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}

	if len(songs) == 0 {
		return nil, model.ErrNoResult
	}

	return songs[0], nil
}

// FindSongsByLibraryID finds a library's songs by ID: archived or active ones, or both when archived is nil.
func (r *ReadTX) FindSongsByLibraryID(ctx context.Context, libraryID string, archived *bool) ([]*model.Song, error) {
	// The song list is paginated client-side, so return the whole library rather than a page.
	stmt, args, err := litex.BuildQuery("songs", "id",
		songColumns,
		nil,
		func(where []string, args []any) ([]string, []any) {
			where, args = append(where, litex.Where("libraryID", litex.OpExact)), append(args, libraryID)

			if archived != nil {
				where, args = append(where, litex.Where("archived", litex.OpExact)), append(args, *archived)
			}

			return where, args
		})
	if err != nil {
		return nil, fmt.Errorf("build query: %w", err)
	}

	songs := make([]*model.Song, 0)

	if err = r.Find(ctx, stmt, args, func(rows *sql.Rows) error {
		return scanSong(rows, &songs)
	}); err != nil {
		return nil, fmt.Errorf("find: %w", err)
	}

	return songs, nil
}

// UpdateSong saves an existing song's metadata, location and flags.
func (w *WriteTX) UpdateSong(ctx context.Context, song *model.Song) error {
	if err := song.Validate(); err != nil {
		return fmt.Errorf("validate song: %w", err)
	}

	if _, err := w.FindSongByID(ctx, song.ID); err != nil {
		return fmt.Errorf("find: %w", err)
	}

	query, args, err := litex.UpdateQuery("songs", func(fields []string, args []any) ([]string, []any) {
		fields, args = append(fields, "artist"), append(args, song.Artist)
		fields, args = append(fields, "name"), append(args, song.Name)
		fields, args = append(fields, "album"), append(args, song.Album)
		fields, args = append(fields, "genre"), append(args, song.Genre)
		fields, args = append(fields, "year"), append(args, song.Year)
		fields, args = append(fields, "icon"), append(args, song.Icon)
		fields, args = append(fields, "charter"), append(args, song.Charter)
		fields, args = append(fields, "directory"), append(args, song.Directory)
		fields, args = append(fields, "allowlisted"), append(args, song.Allowlisted)
		fields, args = append(fields, "archived"), append(args, song.Archived)
		fields, args = append(fields, "audioCodec"), append(args, song.AudioCodec)
		fields, args = append(fields, "audioBitrate"), append(args, song.AudioBitrate)
		fields, args = append(fields, "hasNotesChart"), append(args, song.HasNotesChart)
		fields, args = append(fields, "hasNotesMid"), append(args, song.HasNotesMid)
		fields, args = append(fields, "hasValidDifficulty"), append(args, song.HasValidDifficulty)
		fields, args = append(fields, "instruments"), append(args, song.RawInstruments)
		fields, args = append(fields, "generated"), append(args, strings.Join(song.Generated, ","))
		fields, args = append(fields, "downloadURL"), append(args, song.DownloadURL)
		fields, args = append(fields, "downloadHash"), append(args, song.DownloadHash)
		fields, args = append(fields, "downloadSource"), append(args, song.DownloadSource)
		fields, args = append(fields, "chartHash"), append(args, song.ChartHash)

		return fields, args
	})
	if err != nil {
		return fmt.Errorf("build update: %w", err)
	}

	args = append(args, song.ID)
	if _, err = w.Exec(ctx, query+" WHERE id = ?", args...); err != nil {
		return fmt.Errorf("exec: %w", err)
	}

	return nil
}

// scanSong scans a single song row and appends it to the destination slice.
func scanSong(rows *sql.Rows, dest *[]*model.Song) error {
	var addedAt int64
	var generated string
	var song model.Song
	if err := rows.Scan(
		&song.ID,
		&song.LibraryID,
		&song.Directory,
		&song.Artist,
		&song.Name,
		&song.Album,
		&song.Genre,
		&song.Year,
		&song.Icon,
		&song.Charter,
		&song.HasNotesChart,
		&song.HasNotesMid,
		&song.HasValidDifficulty,
		&song.RawInstruments,
		&song.Allowlisted,
		&song.Archived,
		&song.AudioCodec,
		&song.AudioBitrate,
		&addedAt,
		&generated,
		&song.DownloadURL,
		&song.DownloadHash,
		&song.DownloadSource,
		&song.ChartHash,
	); err != nil {
		return fmt.Errorf("scan: %w", err)
	}

	if generated != "" {
		song.Generated = strings.Split(generated, ",")
	}

	song.AddedAt = timeOrZero(addedAt)

	*dest = append(*dest, &song)

	return nil
}

// timeOrZero reads a stored unix time back, with 0 meaning unset.
func timeOrZero(unix int64) time.Time {
	if unix <= 0 {
		return time.Time{}
	}

	return time.Unix(unix, 0)
}

// unixOrZero stores an unset time as 0 rather than the zero time's large negative unix value.
func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}

	return t.Unix()
}
