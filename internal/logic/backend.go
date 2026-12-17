package logic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/robtme/chart-media-manager/internal/http/client"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// songDownloader stages songs from a remote or server library's source for ingest.
type songDownloader struct {
	// source returns how to stage song.
	source func(song *model.Song) ingestSource
	// fromOrigin is set when songs with an origin are downloaded from there instead (see originSource).
	fromOrigin bool
}

// libraryBackend does one type of library's work. Service methods taking a library ID resolve it with
// backend, so no caller (UI, CLI or admin API) picks a method by library type. An action a type can't
// do returns model.ErrLibraryUnsupported.
type libraryBackend interface {
	// albumArt returns a song's art as a data URL, or "" when it has none.
	albumArt(ctx context.Context, songID string) (art string, err error)
	// catalog lists what a remote or server library's source offers, fresh, for a sync.
	catalog(ctx context.Context) (songs []*model.Song, err error)
	// cleanup archives what scan lists, by the given rules (this instance's when nil). ExecuteCleanup takes
	// local libraries together instead, so duplicates span them.
	cleanup(ctx context.Context, cleanup *model.CleanupSettings) (err error)
	// deleteArchived deletes every archived song with its files.
	deleteArchived(ctx context.Context) (err error)
	// deleteSong deletes a song, active or archived, with its files. On a server library a downloaded copy
	// goes from the server too, or the next sync would bring it back.
	deleteSong(ctx context.Context, songID string) (err error)
	// downloader returns how to download songs from a remote or server library's source. A remote library's
	// songs with an origin download from there, sparing the owner's bandwidth, and the rest (or an origin
	// that fails) from the share; a manifest link has no share, so only origins.
	downloader(ctx context.Context) (downloader songDownloader, err error)
	// generateAll (re)generates the lower difficulties of every song in the library, reporting progress. A
	// server library generates on the server, then in its synced folder's copies.
	generateAll(ctx context.Context, onProgress model.ProgressFunc) (err error)
	// generateDifficulties (re)generates the lower difficulties a song's chart lacks, returning the
	// sections generated. A server library generates on the server and in any downloaded copy; generation
	// is deterministic, so both end up with the same chart and the next sync leaves the copy alone.
	generateDifficulties(ctx context.Context, songID string) (sections []string, err error)
	// index re-reads a library's songs from its folder, or has its server do so.
	index(ctx context.Context) (err error)
	// ingest imports sources into the library, judged by the given cleanup rules (this instance's when nil).
	ingest(ctx context.Context, sources []ingestSource, cleanup *model.CleanupSettings) (result *model.IngestResult, err error)
	// removeGenerated takes a song's generated difficulties back out.
	removeGenerated(ctx context.Context, songID string) (err error)
	// removeGeneratedAll takes every song's generated difficulties back out, reporting progress. A server
	// library removes them on the server, then from its synced folder's copies.
	removeGeneratedAll(ctx context.Context, onProgress model.ProgressFunc) (err error)
	// restoreArchived restores every archived song, reporting progress.
	restoreArchived(ctx context.Context, onProgress model.ProgressFunc) (err error)
	// restoreSong restores an archived song to its library.
	restoreSong(ctx context.Context, songID string) (err error)
	// scan lists what a cleanup of the library would archive, by the given rules (this instance's when
	// nil). ScanLibrary takes local libraries together instead, so duplicates span them.
	scan(ctx context.Context, cleanup *model.CleanupSettings) (results *model.ScanResults, err error)
	// setAllowlisted sets whether cleanup must never archive a song.
	setAllowlisted(ctx context.Context, songID string, allowlisted bool) (err error)
	// songs lists active songs, or archived ones when archived is true. Only a local library lists both when
	// it's nil; other types flag local copies Downloaded.
	songs(ctx context.Context, archived *bool) (songs []*model.Song, err error)
	// updateSong saves a song's editable metadata; the rest of the song is left as stored.
	updateSong(ctx context.Context, song *model.Song) (err error)
}

// DeleteAllArchivedSongs permanently deletes a library's archived songs.
func (s *Service) DeleteAllArchivedSongs(ctx context.Context, libraryID string) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.deleteArchived(ctx)
}

// DeleteSong deletes a song, active or archived, with its files. A downloaded copy of a server library's
// song is deleted on the server too, or the next sync would bring it back.
func (s *Service) DeleteSong(ctx context.Context, libraryID string, songID string) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.deleteSong(ctx, songID)
}

// FindSongsByLibraryID lists a library's songs, per libraryBackend.songs, that match filter.
func (s *Service) FindSongsByLibraryID(ctx context.Context, libraryID string, filter *model.SongFilter) ([]*model.Song, error) {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return nil, err
	}

	if filter == nil {
		return b.songs(ctx, nil)
	}

	songs, err := b.songs(ctx, filter.Archived)
	if err != nil {
		return nil, err
	}

	// A new slice: a catalog's songs may be shared with its cache.
	matched := make([]*model.Song, 0, len(songs))

	for _, song := range songs {
		if filter.Matches(song) {
			matched = append(matched, song)
		}
	}

	return matched, nil
}

// GenerateLibraryDifficulties generates the missing difficulties of every song in a library that lacks
// some, and regenerates those already generated so they pick up a newer generator.
func (s *Service) GenerateLibraryDifficulties(ctx context.Context, libraryID string, onProgress model.ProgressFunc) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.generateAll(ctx, onProgress)
}

// GenerateSongDifficulties generates the Hard, Medium and Easy parts a song's notes file lacks from its
// Expert ones, per notes.Reduce, replacing any generated before. It returns the sections generated and
// records them in song.ini.
func (s *Service) GenerateSongDifficulties(ctx context.Context, libraryID string, songID string) ([]string, error) {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return nil, err
	}

	return b.generateDifficulties(ctx, songID)
}

// GetSongAlbumArt returns a song's art as a data URL, or "" when it has none. Data URLs behave the same
// in Wails dev and production builds, unlike relative asset URLs.
func (s *Service) GetSongAlbumArt(ctx context.Context, libraryID string, songID string) (string, error) {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return "", err
	}

	return b.albumArt(ctx, songID)
}

// ImportSongsToLibrary ingests song folders, archives and game packages from the given paths into a
// library. A non-nil cleanup replaces this instance's cleanup rules for judging them.
func (s *Service) ImportSongsToLibrary(ctx context.Context, libraryID string, paths []string, cleanup *model.CleanupSettings) (*model.IngestResult, error) {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return nil, err
	}

	return b.ingest(ctx, pathSources(paths), cleanup)
}

// IndexLibrary re-reads a library's songs from its folder, or has its server do so.
func (s *Service) IndexLibrary(ctx context.Context, libraryID string) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.index(ctx)
}

// RemoveLibraryGeneratedDifficulties takes every song's generated difficulties back out of a library.
func (s *Service) RemoveLibraryGeneratedDifficulties(ctx context.Context, libraryID string, onProgress model.ProgressFunc) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.removeGeneratedAll(ctx, onProgress)
}

// RemoveSongGeneratedDifficulties takes the difficulties generated for a song back out of its chart.
func (s *Service) RemoveSongGeneratedDifficulties(ctx context.Context, libraryID string, songID string) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.removeGenerated(ctx, songID)
}

// RestoreAllArchived restores every archived song in a library.
func (s *Service) RestoreAllArchived(ctx context.Context, libraryID string, onProgress model.ProgressFunc) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.restoreArchived(ctx, onProgress)
}

// RestoreSong restores an archived song to its library.
func (s *Service) RestoreSong(ctx context.Context, libraryID string, songID string) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.restoreSong(ctx, songID)
}

// SetSongAllowlisted sets whether cleanup must never archive a song.
func (s *Service) SetSongAllowlisted(ctx context.Context, libraryID string, songID string, allowlisted bool) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.setAllowlisted(ctx, songID, allowlisted)
}

// UpdateSong saves a song's editable metadata (name, artist, album, genre, year, charter, icon). Only
// those fields are read from song, so a partial copy can't move the song or reset its flags.
func (s *Service) UpdateSong(ctx context.Context, libraryID string, song *model.Song) error {
	b, err := s.backend(ctx, libraryID)
	if err != nil {
		return err
	}

	return b.updateSong(ctx, song)
}

// backend resolves a library ID to its type's backend.
func (s *Service) backend(ctx context.Context, libraryID string) (libraryBackend, error) { //nolint:ireturn // Picking the type's implementation is the point.
	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return nil, err
	}

	return s.backendOf(library)
}

// backendOf returns a loaded library's backend.
func (s *Service) backendOf(library *model.Library) (libraryBackend, error) { //nolint:ireturn // As for backend.
	switch library.Type {
	case model.LibraryLocal:
		return &localBackend{s: s, lib: library}, nil
	case model.LibraryRemote:
		return &remoteBackend{s: s, lib: library}, nil
	case model.LibraryServer:
		return &serverBackend{s: s, lib: library}, nil
	}

	return nil, fmt.Errorf("library %s: %w", library.Name, model.ErrLibraryInvalidType)
}

// catalogSongs lists a remote or server library's active songs (see mergeCatalog). A source that can't be
// reached still lists what's downloaded here.
func (s *Service) catalogSongs(ctx context.Context, library *model.Library, load func() ([]*model.Song, error)) ([]*model.Song, error) {
	local, err := s.songRows(ctx, library.ID, new(false))
	if err != nil {
		return nil, err
	}

	catalog, err := load()
	if err != nil {
		// A cancelled call's result is dropped, so there's nothing to fall back to or warn about.
		if ctx.Err() != nil {
			return nil, err
		}

		s.logger.Warn().Err(err).Str("libraryID", library.ID).Msg("Catalog unavailable; listing downloaded songs only")
	}

	return mergeCatalog(local, catalog), nil
}

// cleanupRules returns cleanup, or this instance's own rules when it's nil.
func (s *Service) cleanupRules(cleanup *model.CleanupSettings) *model.CleanupSettings {
	if cleanup != nil {
		return cleanup
	}

	return s.settings.Load().Cleanup()
}

// librarySong returns the song when it's a row in library, or model.ErrNoResult.
func (s *Service) librarySong(ctx context.Context, library *model.Library, songID string) (*model.Song, error) {
	song, err := s.FindSongByID(ctx, songID)
	if err != nil {
		return nil, err
	}

	if song.LibraryID != library.ID {
		return nil, fmt.Errorf("song %s in library %s: %w", songID, library.ID, model.ErrNoResult)
	}

	return song, nil
}

// localCopy returns the song when songID is a row in library, reporting whether it is: a remote or
// server library's downloaded copy, as opposed to a song only its source holds.
func (s *Service) localCopy(ctx context.Context, library *model.Library, songID string) (*model.Song, bool, error) {
	song, err := s.librarySong(ctx, library, songID)
	if errors.Is(err, model.ErrNoResult) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, err
	}

	return song, true, nil
}

// mergeCatalog lists a remote or server library's catalog against what's downloaded here: the local rows
// flagged Downloaded, then the catalog songs with no local copy (matched by model.SongKey, as sync
// matches). Catalog songs may be shared with a cache, so they're appended unmodified.
func mergeCatalog(local []*model.Song, catalog []*model.Song) []*model.Song {
	seen := make(map[string]bool, len(local))
	merged := make([]*model.Song, 0, max(len(local), len(catalog)))

	for _, song := range local {
		song.Downloaded = true
		seen[model.SongKey(song.Artist, song.Name, song.Charter)] = true
		merged = append(merged, song)
	}

	for _, song := range catalog {
		if !seen[model.SongKey(song.Artist, song.Name, song.Charter)] {
			merged = append(merged, song)
		}
	}

	return merged
}

// localBackend is a library in a folder this CMM manages.
type localBackend struct {
	unsupportedBackend

	s   *Service
	lib *model.Library
}

func (b *localBackend) albumArt(ctx context.Context, songID string) (string, error) {
	song, err := b.s.librarySong(ctx, b.lib, songID)
	if err != nil {
		return "", err
	}

	return b.s.localSongArt(b.lib, song)
}

func (b *localBackend) deleteArchived(ctx context.Context) error {
	return b.s.deleteArchivedRows(ctx, b.lib)
}

func (b *localBackend) deleteSong(ctx context.Context, songID string) error {
	song, err := b.s.librarySong(ctx, b.lib, songID)
	if err != nil {
		return err
	}

	return b.s.deleteSongRow(ctx, b.lib, song)
}

func (b *localBackend) generateAll(ctx context.Context, onProgress model.ProgressFunc) error {
	return b.s.generateRows(ctx, b.lib, onProgress)
}

func (b *localBackend) generateDifficulties(ctx context.Context, songID string) ([]string, error) {
	song, err := b.s.librarySong(ctx, b.lib, songID)
	if err != nil {
		return nil, err
	}

	return b.s.generateSongDifficulties(ctx, b.lib, song)
}

func (b *localBackend) index(ctx context.Context) error {
	return b.s.indexFolder(ctx, b.lib.ID)
}

func (b *localBackend) ingest(ctx context.Context, sources []ingestSource, cleanup *model.CleanupSettings) (*model.IngestResult, error) {
	return b.s.ingest(ctx, b.lib, deliverLocal, cleanup, sources)
}

func (b *localBackend) removeGenerated(ctx context.Context, songID string) error {
	song, err := b.s.librarySong(ctx, b.lib, songID)
	if err != nil {
		return err
	}

	return b.s.removeSongGenerated(ctx, b.lib, song)
}

func (b *localBackend) removeGeneratedAll(ctx context.Context, onProgress model.ProgressFunc) error {
	return b.s.removeGeneratedRows(ctx, b.lib, onProgress)
}

func (b *localBackend) restoreArchived(ctx context.Context, onProgress model.ProgressFunc) error {
	return b.s.restoreArchivedRows(ctx, b.lib, onProgress)
}

func (b *localBackend) restoreSong(ctx context.Context, songID string) error {
	song, err := b.s.librarySong(ctx, b.lib, songID)
	if err != nil || !song.Archived {
		return err
	}

	return b.s.restoreSong(ctx, b.lib, song)
}

func (b *localBackend) setAllowlisted(ctx context.Context, songID string, allowlisted bool) error {
	return b.s.setRowAllowlisted(ctx, b.lib, songID, allowlisted)
}

func (b *localBackend) songs(ctx context.Context, archived *bool) ([]*model.Song, error) {
	return b.s.songRows(ctx, b.lib.ID, archived)
}

func (b *localBackend) updateSong(ctx context.Context, song *model.Song) error {
	return b.s.updateSongRow(ctx, b.lib, song)
}

// unsupportedBackend refuses every action; a backend embeds it and implements what its type can do.
type unsupportedBackend struct{}

func (unsupportedBackend) albumArt(context.Context, string) (string, error) {
	return "", model.ErrLibraryUnsupported
}

func (unsupportedBackend) catalog(context.Context) ([]*model.Song, error) {
	return nil, model.ErrLibraryUnsupported
}

func (unsupportedBackend) cleanup(context.Context, *model.CleanupSettings) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) deleteArchived(context.Context) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) deleteSong(context.Context, string) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) downloader(context.Context) (songDownloader, error) {
	return songDownloader{}, model.ErrLibraryUnsupported
}

func (unsupportedBackend) generateAll(context.Context, model.ProgressFunc) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) generateDifficulties(context.Context, string) ([]string, error) {
	return nil, model.ErrLibraryUnsupported
}

func (unsupportedBackend) index(context.Context) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) ingest(context.Context, []ingestSource, *model.CleanupSettings) (*model.IngestResult, error) {
	return nil, model.ErrLibraryUnsupported
}

func (unsupportedBackend) removeGenerated(context.Context, string) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) removeGeneratedAll(context.Context, model.ProgressFunc) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) restoreArchived(context.Context, model.ProgressFunc) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) restoreSong(context.Context, string) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) scan(context.Context, *model.CleanupSettings) (*model.ScanResults, error) {
	return nil, model.ErrLibraryUnsupported
}

func (unsupportedBackend) setAllowlisted(context.Context, string, bool) error {
	return model.ErrLibraryUnsupported
}

func (unsupportedBackend) songs(context.Context, *bool) ([]*model.Song, error) {
	return nil, model.ErrLibraryUnsupported
}

func (unsupportedBackend) updateSong(context.Context, *model.Song) error {
	return model.ErrLibraryUnsupported
}

// remoteBackend is another CMM's shared library: read-only here, except that a downloaded copy can be
// deleted (the next sync downloads it again).
type remoteBackend struct {
	unsupportedBackend

	s   *Service
	lib *model.Library
}

func (b *remoteBackend) albumArt(ctx context.Context, songID string) (string, error) {
	song, local, err := b.s.localCopy(ctx, b.lib, songID)
	if err != nil {
		return "", err
	}

	if local {
		return b.s.localSongArt(b.lib, song)
	}

	return b.s.remoteArt(ctx, b.lib, songID)
}

func (b *remoteBackend) catalog(ctx context.Context) ([]*model.Song, error) {
	if !isManifestURL(b.lib.URL) {
		if err := b.s.CheckRemoteLibrary(ctx, b.lib.URL); err != nil {
			return nil, fmt.Errorf("check remote library: %w", err)
		}
	}

	// Revalidated by ETag, so an unchanged catalog isn't downloaded again.
	return b.s.remoteManifestSongs(ctx, b.lib)
}

func (b *remoteBackend) deleteSong(ctx context.Context, songID string) error {
	song, local, err := b.s.localCopy(ctx, b.lib, songID)
	if err != nil {
		return err
	}

	// Only a downloaded copy is this CMM's to delete.
	if !local {
		return model.ErrLibraryUnsupported
	}

	return b.s.deleteSongRow(ctx, b.lib, song)
}

func (b *remoteBackend) downloader(context.Context) (songDownloader, error) {
	if isManifestURL(b.lib.URL) {
		return songDownloader{fromOrigin: true, source: func(song *model.Song) ingestSource {
			source := b.s.originSource(song, nil)
			stage := source.stage
			source.stage = func(ctx context.Context, dir string) error {
				err := stage(ctx, dir)
				if errors.Is(err, errOriginPack) {
					b.s.failedOrigins.Store(failedOriginKey(b.lib.ID, song), true)
				}

				return err
			}

			return source
		}}, nil
	}

	share, err := newRemoteClient(b.lib.URL)
	if err != nil {
		return songDownloader{}, err
	}

	return songDownloader{fromOrigin: true, source: func(song *model.Song) ingestSource {
		if hasOrigin(song) {
			return b.s.originSource(song, share.DownloadSong)
		}

		return downloadedSource(song, share.DownloadSong)
	}}, nil
}

func (b *remoteBackend) index(ctx context.Context) error {
	return b.s.indexFolder(ctx, b.lib.ID)
}

func (b *remoteBackend) songs(ctx context.Context, archived *bool) ([]*model.Song, error) {
	// Another CMM's archive isn't shared.
	if archived != nil && *archived {
		return []*model.Song{}, nil
	}

	return b.s.catalogSongs(ctx, b.lib, func() ([]*model.Song, error) { return b.s.remoteManifestSongs(ctx, b.lib) })
}

// serverBackend is a library on a connected server, administered and synced over its admin API. A song
// ID is either the server's own or a downloaded copy's row here; a write to a copy goes to the server's
// copies too (matched by model.SongKey, as sync matches), or the next sync would undo it.
type serverBackend struct {
	s   *Service
	lib *model.Library
}

func (b *serverBackend) albumArt(ctx context.Context, songID string) (string, error) {
	song, local, err := b.s.localCopy(ctx, b.lib, songID)
	if err != nil {
		return "", err
	}

	if local {
		return b.s.localSongArt(b.lib, song)
	}

	return b.s.cachedArt("server:"+b.lib.ServerID+":"+songID, remoteArtTTL, func() (string, error) {
		admin, err := b.client(ctx)
		if err != nil {
			return "", err
		}

		art, err := admin.FindAdminSongArt(ctx, b.lib.ServerLibraryID, songID)
		if err != nil {
			return "", fmt.Errorf("find server song art: %w", err)
		}

		return art, nil
	})
}

func (b *serverBackend) catalog(ctx context.Context) ([]*model.Song, error) {
	admin, err := b.client(ctx)
	if err != nil {
		return nil, err
	}

	return b.serverSongs(ctx, admin, false)
}

func (b *serverBackend) cleanup(ctx context.Context, cleanup *model.CleanupSettings) error {
	admin, err := b.client(ctx)
	if err != nil {
		return err
	}
	defer b.changed()

	// The server judges songs by this instance's rules, not whatever it has stored.
	if err = admin.CleanupAdminLibrary(ctx, b.lib.ServerLibraryID, b.s.cleanupRules(cleanup)); err != nil {
		return fmt.Errorf("clean up server library: %w", err)
	}

	return nil
}

func (b *serverBackend) deleteArchived(ctx context.Context) error {
	admin, err := b.client(ctx)
	if err != nil {
		return err
	}
	defer b.changed()

	songs, err := b.serverSongs(ctx, admin, true)
	if err != nil {
		return err
	}

	return b.s.eachSong(songs, "deleted", nil, func(song *model.Song) error {
		if err := admin.DeleteAdminSong(ctx, b.lib.ServerLibraryID, song.ID); err != nil {
			return fmt.Errorf("delete server song: %w", err)
		}

		return nil
	})
}

func (b *serverBackend) deleteSong(ctx context.Context, songID string) error {
	// Every server copy goes, or a second one would be synced straight back.
	return b.writeThrough(ctx, songID, false,
		func(admin *client.Client, serverSongID string) error {
			if err := admin.DeleteAdminSong(ctx, b.lib.ServerLibraryID, serverSongID); err != nil {
				return fmt.Errorf("delete server song: %w", err)
			}

			return nil
		},
		func(song *model.Song) error { return b.s.deleteSongRow(ctx, b.lib, song) },
	)
}

func (b *serverBackend) downloader(ctx context.Context) (songDownloader, error) {
	admin, err := b.client(ctx)
	if err != nil {
		return songDownloader{}, err
	}

	return songDownloader{source: func(song *model.Song) ingestSource {
		return downloadedSource(song, func(ctx context.Context, songID string, dst io.Writer) error {
			return admin.DownloadAdminSong(ctx, b.lib.ServerLibraryID, songID, dst)
		})
	}}, nil
}

func (b *serverBackend) generateAll(ctx context.Context, onProgress model.ProgressFunc) error {
	return b.eachServerSong(ctx, "given difficulties", onProgress,
		func(song *model.Song) bool { return lacksDifficulties(song) || len(song.Generated) > 0 },
		func(admin *client.Client, song *model.Song) error {
			if _, err := admin.GenerateAdminSongDifficulties(ctx, b.lib.ServerLibraryID, song.ID); err != nil {
				return fmt.Errorf("generate server difficulties: %w", err)
			}

			return nil
		},
		func() error { return b.s.generateRows(ctx, b.lib, nil) },
	)
}

func (b *serverBackend) generateDifficulties(ctx context.Context, songID string) ([]string, error) {
	var added []string

	err := b.writeThrough(ctx, songID, true,
		func(admin *client.Client, serverSongID string) error {
			var err error
			if added, err = admin.GenerateAdminSongDifficulties(ctx, b.lib.ServerLibraryID, serverSongID); err != nil {
				return fmt.Errorf("generate server difficulties: %w", err)
			}

			return nil
		},
		func(song *model.Song) error {
			var err error
			added, err = b.s.generateSongDifficulties(ctx, b.lib, song)

			return err
		},
	)

	return added, err
}

func (b *serverBackend) index(ctx context.Context) error {
	admin, err := b.client(ctx)
	if err != nil {
		return err
	}
	defer b.changed()

	if err = admin.IndexAdminLibrary(ctx, b.lib.ServerLibraryID); err != nil {
		return fmt.Errorf("index server library: %w", err)
	}

	return nil
}

func (b *serverBackend) ingest(ctx context.Context, sources []ingestSource, cleanup *model.CleanupSettings) (*model.IngestResult, error) {
	admin, err := b.client(ctx)
	if err != nil {
		return nil, err
	}
	defer b.changed()

	// Asked per upload, since the server installs Onyx after it starts; unknown means convert here.
	to := deliverUpload
	if info, err := admin.FindAdminLibraries(ctx); err == nil && info.Onyx {
		to = deliverUploadRaw
	}

	return b.s.ingest(ctx, b.lib, to, cleanup, sources)
}

func (b *serverBackend) removeGenerated(ctx context.Context, songID string) error {
	return b.writeThrough(ctx, songID, true,
		func(admin *client.Client, serverSongID string) error {
			if err := admin.RemoveAdminSongGeneratedDifficulties(ctx, b.lib.ServerLibraryID, serverSongID); err != nil {
				return fmt.Errorf("remove server generated difficulties: %w", err)
			}

			return nil
		},
		func(song *model.Song) error { return b.s.removeSongGenerated(ctx, b.lib, song) },
	)
}

func (b *serverBackend) removeGeneratedAll(ctx context.Context, onProgress model.ProgressFunc) error {
	return b.eachServerSong(ctx, "cleared of generated difficulties", onProgress,
		func(song *model.Song) bool { return len(song.Generated) > 0 },
		func(admin *client.Client, song *model.Song) error {
			if err := admin.RemoveAdminSongGeneratedDifficulties(ctx, b.lib.ServerLibraryID, song.ID); err != nil {
				return fmt.Errorf("remove server generated difficulties: %w", err)
			}

			return nil
		},
		func() error { return b.s.removeGeneratedRows(ctx, b.lib, nil) },
	)
}

func (b *serverBackend) restoreArchived(ctx context.Context, onProgress model.ProgressFunc) error {
	admin, err := b.client(ctx)
	if err != nil {
		return err
	}
	defer b.changed()

	songs, err := b.serverSongs(ctx, admin, true)
	if err != nil {
		return err
	}

	return b.s.eachSong(songs, "restored", onProgress, func(song *model.Song) error {
		if err := admin.RestoreAdminSong(ctx, b.lib.ServerLibraryID, song.ID); err != nil {
			return fmt.Errorf("restore server song: %w", err)
		}

		return nil
	})
}

func (b *serverBackend) restoreSong(ctx context.Context, songID string) error {
	admin, err := b.client(ctx)
	if err != nil {
		return err
	}
	defer b.changed()

	if err = admin.RestoreAdminSong(ctx, b.lib.ServerLibraryID, songID); err != nil {
		return fmt.Errorf("restore server song: %w", err)
	}

	return nil
}

func (b *serverBackend) scan(ctx context.Context, cleanup *model.CleanupSettings) (*model.ScanResults, error) {
	admin, err := b.client(ctx)
	if err != nil {
		return nil, err
	}

	results, err := admin.ScanAdminLibrary(ctx, b.lib.ServerLibraryID, b.s.cleanupRules(cleanup))
	if err != nil {
		return nil, fmt.Errorf("scan server library: %w", err)
	}

	for _, songs := range [][]*model.Song{results.ValidSongs, results.InvalidSongs, results.SongsToArchive} {
		b.fileUnderLibrary(songs)
	}

	return results, nil
}

func (b *serverBackend) setAllowlisted(ctx context.Context, songID string, allowlisted bool) error {
	return b.writeThrough(ctx, songID, false,
		func(admin *client.Client, serverSongID string) error {
			if err := admin.SetAdminSongAllowlisted(ctx, b.lib.ServerLibraryID, serverSongID, allowlisted); err != nil {
				return fmt.Errorf("allowlist server song: %w", err)
			}

			return nil
		},
		func(song *model.Song) error { return b.s.setRowAllowlisted(ctx, b.lib, song.ID, allowlisted) },
	)
}

func (b *serverBackend) songs(ctx context.Context, archived *bool) ([]*model.Song, error) {
	if archived != nil && *archived {
		admin, err := b.client(ctx)
		if err != nil {
			return nil, err
		}

		return b.serverSongs(ctx, admin, true)
	}

	return b.s.catalogSongs(ctx, b.lib, func() ([]*model.Song, error) { return b.activeSongs(ctx) })
}

func (b *serverBackend) updateSong(ctx context.Context, song *model.Song) error {
	return b.writeThrough(ctx, song.ID, true,
		func(admin *client.Client, serverSongID string) error {
			edited := *song
			edited.ID = serverSongID

			if err := admin.UpdateAdminSong(ctx, b.lib.ServerLibraryID, &edited); err != nil {
				return fmt.Errorf("update server song: %w", err)
			}

			return nil
		},
		func(*model.Song) error { return b.s.updateSongRow(ctx, b.lib, song) },
	)
}

// activeSongs lists the server library's active songs, cached until the server is written to or its
// libraries are refreshed, so reopening the library or paging a search doesn't refetch them all.
func (b *serverBackend) activeSongs(ctx context.Context) ([]*model.Song, error) {
	s := b.s

	// The listing is stored in the map taken here: one dropped meanwhile by a write is no longer in the
	// cache, so a listing fetched before that write can't be stored over it.
	s.serverMu.Lock()
	byLibrary := s.serverSongs[b.lib.ServerID]
	if byLibrary == nil {
		byLibrary = make(map[string][]*model.Song)
		s.serverSongs[b.lib.ServerID] = byLibrary
	}

	songs, cached := byLibrary[b.lib.ID]
	s.serverMu.Unlock()

	if cached {
		return songs, nil
	}

	admin, err := b.client(ctx)
	if err != nil {
		return nil, err
	}

	if songs, err = b.serverSongs(ctx, admin, false); err != nil {
		return nil, err
	}

	s.serverMu.Lock()
	byLibrary[b.lib.ID] = songs
	s.serverMu.Unlock()

	return songs, nil
}

// changed drops cached copies of the server's songs after a write.
func (b *serverBackend) changed() {
	b.s.forgetServerSongs(b.lib.ServerID)
}

func (b *serverBackend) client(ctx context.Context) (*client.Client, error) {
	return b.s.adminClient(ctx, b.lib.ServerID)
}

// eachServerSong applies op to the server's active songs that want it, then runs local on the synced
// folder's copies, reporting the server's progress. Both run even when the other fails.
func (b *serverBackend) eachServerSong(ctx context.Context, done string, onProgress model.ProgressFunc, want func(*model.Song) bool, op func(*client.Client, *model.Song) error, local func() error) error {
	admin, err := b.client(ctx)
	if err != nil {
		return err
	}
	defer b.changed()

	songs, err := b.serverSongs(ctx, admin, false)
	if err != nil {
		return err
	}

	remoteErr := b.s.eachSong(slices.DeleteFunc(songs, func(song *model.Song) bool { return !want(song) }), done, onProgress,
		func(song *model.Song) error { return op(admin, song) })

	return errors.Join(remoteErr, local())
}

// fileUnderLibrary files the server's songs under this library's row, as callers address them.
func (b *serverBackend) fileUnderLibrary(songs []*model.Song) {
	for _, song := range songs {
		song.LibraryID = b.lib.ID
	}
}

// serverCopies returns the server's songs a downloaded copy matches by model.SongKey.
func (b *serverBackend) serverCopies(ctx context.Context, admin *client.Client, song *model.Song) ([]*model.Song, error) {
	songs, err := b.serverSongs(ctx, admin, false)
	if err != nil {
		return nil, err
	}

	key := model.SongKey(song.Artist, song.Name, song.Charter)
	copies := make([]*model.Song, 0, 1)

	for _, serverSong := range songs {
		if model.SongKey(serverSong.Artist, serverSong.Name, serverSong.Charter) == key {
			copies = append(copies, serverSong)
		}
	}

	return copies, nil
}

// serverSongs lists the server library's active or archived songs, filed under this library's row.
func (b *serverBackend) serverSongs(ctx context.Context, admin *client.Client, archived bool) ([]*model.Song, error) {
	songs, err := admin.FindAdminLibrarySongs(ctx, b.lib.ServerLibraryID, archived)
	if err != nil {
		return nil, fmt.Errorf("list server library songs: %w", err)
	}

	b.fileUnderLibrary(songs)

	return songs, nil
}

// writeThrough applies a write to a song. A server song gets it on the server. A downloaded copy gets it
// on every server copy (matched by its metadata before the write, as sync matches), then locally, or the
// next sync would undo it; requireCopy refuses a copy the server no longer has. The callbacks wrap their
// own errors.
func (b *serverBackend) writeThrough(ctx context.Context, songID string, requireCopy bool, remote func(admin *client.Client, serverSongID string) error, local func(*model.Song) error) error {
	admin, err := b.client(ctx)
	if err != nil {
		return err
	}
	defer b.changed()

	song, isCopy, err := b.s.localCopy(ctx, b.lib, songID)
	if err != nil {
		return err
	}

	if !isCopy {
		return remote(admin, songID)
	}

	copies, err := b.serverCopies(ctx, admin, song)
	if err != nil {
		return err
	}

	if requireCopy && len(copies) == 0 {
		return fmt.Errorf("%w: this song isn't on the server; sync the library and try again", model.ErrNoResult)
	}

	for _, serverSong := range copies {
		if err = remote(admin, serverSong.ID); err != nil {
			return err
		}
	}

	return local(song)
}
