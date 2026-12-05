package logic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// Deleting a server drops its unsynced libraries and keeps a synced one as a local library, so nothing
// is left pointing at the missing server.
func TestDeleteServer(t *testing.T) {
	ctx := context.Background()
	_, _, client, synced := newServerPair(t, true)
	unsynced := &model.Library{Name: "Unsynced", Type: model.LibraryServer, ServerID: "srv", ServerLibraryID: "other"}

	if err := client.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, unsynced) }); err != nil {
		t.Fatal(err)
	}

	if err := client.DeleteServer(ctx, "srv"); err != nil {
		t.Fatal(err)
	}

	if _, err := client.FindLibraryByID(ctx, unsynced.ID); !errors.Is(err, model.ErrNoResult) {
		t.Fatalf("unsynced library lookup = %v, want it deleted", err)
	}

	kept, err := client.FindLibraryByID(ctx, synced.ID)
	if err != nil || kept.Type != model.LibraryLocal || kept.ServerID != "" || kept.Path != synced.Path {
		t.Fatalf("synced library = %+v (%v), want it kept as a local library", kept, err)
	}
}

// A server library's row can be deleted after the library is gone from the server, as when another
// client deleted it.
func TestDeleteServerLibrary(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)

	if err := server.DeleteLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	if err := client.DeleteLibrary(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := client.FindLibraryByID(ctx, mirror.ID); !errors.Is(err, model.ErrNoResult) {
		t.Fatalf("row lookup = %v, want it deleted", err)
	}
}

func TestUpdateServerLibrary(t *testing.T) {
	// A server library is created, updated and deleted on its server through the same calls as any library,
	// and its row here carries the server's settings.
	t.Run("create, update and delete", func(t *testing.T) {
		ctx := context.Background()
		server, _, client, _ := newServerPair(t, false)

		library := &model.Library{
			Name:          "Shared Songs",
			Type:          model.LibraryServer,
			ServerID:      "srv",
			Path:          filepath.Join(t.TempDir(), "Sync"),
			ServerLibrary: &model.Library{Path: filepath.Join(t.TempDir(), "OnServer")},
		}

		if err := client.CreateLibrary(ctx, library); err != nil {
			t.Fatal(err)
		}

		onServer, err := server.FindLibraryByID(ctx, library.ServerLibraryID)
		if err != nil || onServer.Name != "Shared Songs" || onServer.Type != model.LibraryLocal {
			t.Fatalf("server's library = %+v (%v), want a local library named Shared Songs", onServer, err)
		}

		row, err := client.FindLibraryByID(ctx, library.ID)
		if err != nil || row.ServerLibrary == nil || row.ServerLibrary.Path != onServer.Path || row.Path != library.Path {
			t.Fatalf("row = %+v (%v), want the sync folder and the server's settings", row, err)
		}

		// Sharing on the server mints the token there; no client invents one.
		row.Name = "Renamed"
		row.ServerLibrary.Shared = true

		if err = client.UpdateLibrary(ctx, row); err != nil {
			t.Fatal(err)
		}

		if onServer, err = server.FindLibraryByID(ctx, library.ServerLibraryID); err != nil || onServer.Name != "Renamed" || !onServer.Served() {
			t.Fatalf("server's library = %+v (%v), want it renamed and shared with a token", onServer, err)
		}

		if row, err = client.FindLibraryByID(ctx, library.ID); err != nil || !row.ServerLibrary.Served() {
			t.Fatalf("row's server settings = %+v (%v), want them shared", row.ServerLibrary, err)
		}

		if err = client.DeleteLibrary(ctx, library.ID); err != nil {
			t.Fatal(err)
		}

		if _, err = server.FindLibraryByID(ctx, library.ServerLibraryID); !errors.Is(err, model.ErrNoResult) {
			t.Fatalf("server's library lookup = %v, want it deleted", err)
		}

		if _, err = client.FindLibraryByID(ctx, library.ID); !errors.Is(err, model.ErrNoResult) {
			t.Fatalf("row lookup = %v, want it deleted", err)
		}
	})

	// The folder is checked before the server is called, which an offline server would fail.
	t.Run("sync folder in use by another library", func(t *testing.T) {
		ctx := context.Background()
		_, _, client, mirror := newServerPair(t, true)

		libraries, err := client.FindLibraries(ctx)
		if err != nil {
			t.Fatal(err)
		}

		takeServerOffline(t, client)

		update := *mirror
		update.Name = "Renamed"

		for _, library := range libraries {
			if library.Type == model.LibraryLocal {
				update.Path = library.Path
			}
		}

		if err = client.UpdateLibrary(ctx, &update); !errors.Is(err, model.ErrLibraryPathInUse) {
			t.Fatalf("UpdateLibrary() = %v, want %v", err, model.ErrLibraryPathInUse)
		}
	})

	t.Run("rename while the server is offline", func(t *testing.T) {
		ctx := context.Background()
		_, _, client, mirror := newServerPair(t, false)

		takeServerOffline(t, client)

		update := *mirror
		update.Name = "Renamed"

		if err := client.UpdateLibrary(ctx, &update); err == nil {
			t.Fatal("renaming a server library while its server is offline succeeded")
		}

		if row, err := client.FindLibraryByID(ctx, mirror.ID); err != nil || row.Name != mirror.Name {
			t.Fatalf("row = %+v (%v), want its name unchanged", row, err)
		}
	})
}

// A server library lists the server's songs, with the ones downloaded here as their local rows; an
// unreachable server still lists what's downloaded.
func TestServerBackendSongs(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)

	writeSong(t, filepath.Join(serverLib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")
	writeSong(t, filepath.Join(serverLib.Path, "Rift"), "[song]\nname = Rift\nartist = Good Kid\n")
	writeSong(t, filepath.Join(mirror.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")

	if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	if err := client.indexFolder(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	songs, err := client.FindSongsByLibraryID(ctx, mirror.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	downloaded := map[string]bool{}
	for _, song := range songs {
		downloaded[song.Name] = song.Downloaded

		if song.LibraryID != mirror.ID {
			t.Errorf("%s filed under library %s, want %s", song.Name, song.LibraryID, mirror.ID)
		}
	}

	if len(songs) != 2 || !downloaded["Wall"] || downloaded["Rift"] {
		t.Fatalf("songs = %v (name -> downloaded), want Wall downloaded and Rift not", downloaded)
	}

	// Pointing the connection somewhere unreachable.
	takeServerOffline(t, client)

	// The listing above was cached; a refresh drops it, as it would before finding the server gone.
	client.forgetServerSongs("srv")

	if songs, err = client.FindSongsByLibraryID(ctx, mirror.ID, nil); err != nil || strings.Join(songNames(songs), ",") != "Wall" {
		t.Fatalf("offline songs = %v (%v), want only the downloaded Wall", songNames(songs), err)
	}

	// The dashboard caches its count, so an unreachable server must fail it rather than count Wall alone.
	if _, err = client.summarizeCatalog(ctx, mirror); err == nil {
		t.Fatal("offline catalog summary succeeded, want an error")
	}
}

// Editing a downloaded copy changes it on the server too, or the next sync would undo it; a song that
// isn't downloaded is edited on the server, which keeps it where it is.
func TestServerBackendUpdateSong(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)
	ini := "[song]\nname = <color=#ff0000>Wall</color>\nartist = Good Kid\nalbum = Good Kid 4\ncharter = Miscellany\n"

	writeSong(t, filepath.Join(serverLib.Path, "Wall"), ini)
	writeSong(t, filepath.Join(serverLib.Path, "Rift"), "[song]\nname = Rift\nartist = Good Kid\n")
	writeSong(t, filepath.Join(mirror.Path, "Wall"), ini)

	if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	if err := client.indexFolder(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	songs, err := client.FindSongsByLibraryID(ctx, mirror.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]*model.Song{}
	for _, song := range songs {
		byName[model.RemoveColorTags(song.Name)] = song
	}

	edited := *byName["Wall"]
	edited.Name = "Wall"

	if err = client.UpdateSong(ctx, mirror.ID, &edited); err != nil {
		t.Fatal(err)
	}

	serverSongs, err := server.FindSongsByLibraryID(ctx, serverLib.ID, nil)
	if err != nil || strings.Join(songNames(serverSongs), ",") != "Rift,Wall" {
		t.Fatalf("server songs = %v (%v), want Wall renamed and Rift untouched", songNames(serverSongs), err)
	}

	data, err := os.ReadFile(filepath.Join(mirror.Path, "Wall", "song.ini"))
	if err != nil || !regexp.MustCompile(`(?m)^name\s*=\s*Wall$`).Match(data) {
		t.Fatalf("local song.ini = %q (%v), want the new name", data, err)
	}

	// The catalog row carries the server's ID but no directory.
	rift := &model.Song{ID: byName["Rift"].ID, Name: "Rift (Live)", Artist: "Good Kid"}
	if err = client.UpdateSong(ctx, mirror.ID, rift); err != nil {
		t.Fatal(err)
	}

	data, err = os.ReadFile(filepath.Join(serverLib.Path, "Rift", "song.ini"))
	if err != nil || !regexp.MustCompile(`(?m)^name\s*=\s*Rift \(Live\)$`).Match(data) {
		t.Fatalf("server's Rift song.ini = %q (%v), want the new name", data, err)
	}

	if _, err = os.Stat(filepath.Join(serverLib.Path, "song.ini")); err == nil {
		t.Fatal("the edit wrote a song.ini at the library root")
	}
}

// Allowlisting a downloaded copy reaches the server, whose cleanup is the one that runs.
func TestServerBackendSetAllowlisted(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)
	ini := "[song]\nname = Wall\nartist = Good Kid\n"

	writeSong(t, filepath.Join(serverLib.Path, "Wall"), ini)
	writeSong(t, filepath.Join(mirror.Path, "Wall"), ini)

	if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	if err := client.indexFolder(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	local, err := client.songRows(ctx, mirror.ID, nil)
	if err != nil || len(local) != 1 {
		t.Fatalf("local songs = %d (%v), want 1", len(local), err)
	}

	if err = client.SetSongAllowlisted(ctx, mirror.ID, local[0].ID, true); err != nil {
		t.Fatal(err)
	}

	serverSongs, err := server.FindSongsByLibraryID(ctx, serverLib.ID, nil)
	if err != nil || len(serverSongs) != 1 || !serverSongs[0].Allowlisted {
		t.Fatalf("server songs = %+v (%v), want Wall allowlisted", serverSongs, err)
	}

	if local, err = client.songRows(ctx, mirror.ID, nil); err != nil || !local[0].Allowlisted {
		t.Fatalf("local copy = %+v (%v), want it allowlisted", local, err)
	}
}

// Deleting a downloaded copy deletes every server copy too, or the next sync would bring it back; a song
// that isn't downloaded is deleted on the server.
func TestServerBackendDeleteSong(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)

	writeSong(t, filepath.Join(serverLib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")
	writeSong(t, filepath.Join(serverLib.Path, "Rift"), "[song]\nname = Rift\nartist = Good Kid\n")
	writeSong(t, filepath.Join(mirror.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")

	if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	if err := client.indexFolder(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	songs, err := client.FindSongsByLibraryID(ctx, mirror.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, song := range songs {
		if err = client.DeleteSong(ctx, mirror.ID, song.ID); err != nil {
			t.Fatalf("delete %s: %v", song.Name, err)
		}
	}

	if live, _ := songCounts(t, server, serverLib.ID); len(live) != 0 {
		t.Fatalf("server songs = %v, want none", songNames(live))
	}

	if _, err = os.Stat(filepath.Join(mirror.Path, "Wall")); !os.IsNotExist(err) {
		t.Fatalf("local copy's folder still exists (%v)", err)
	}
}

// A server library's archive can be listed, restored and deleted from, as a local one's can.
func TestServerBackendRestoreSong(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, false)
	writeSong(t, filepath.Join(serverLib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")

	// Requiring drums archives the guitar-only song.
	archive := func() {
		t.Helper()

		settings := *client.settings.Load()
		settings.MinRequirements = []model.InstrumentRequirement{{Instrument: "Drums", MinDifficulty: "Expert"}}
		client.settings.Store(&settings)

		if err := client.ExecuteCleanup(ctx, []string{mirror.ID}, nil); err != nil {
			t.Fatal(err)
		}
	}

	archivedSongs := func() []*model.Song {
		t.Helper()

		songs, err := client.FindSongsByLibraryID(ctx, mirror.ID, &model.SongFilter{Archived: new(true)})
		if err != nil {
			t.Fatal(err)
		}

		return songs
	}

	archive()

	archived := archivedSongs()
	if len(archived) != 1 || archived[0].Name != "Wall" || archived[0].Directory != "" {
		t.Fatalf("archived = %+v, want Wall without its directory", archived)
	}

	if err := client.RestoreSong(ctx, mirror.ID, archived[0].ID); err != nil {
		t.Fatal(err)
	}

	if live, _ := songCounts(t, server, serverLib.ID); len(live) != 1 {
		t.Fatalf("server's active songs after restore = %d, want 1", len(live))
	}

	archive()

	archived = archivedSongs()
	if len(archived) != 1 {
		t.Fatalf("archived again = %d, want 1", len(archived))
	}

	stored, err := server.FindSongByID(ctx, archived[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	if err = client.DeleteAllArchivedSongs(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	storedDir, err := songAbsDir(serverLib, stored)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = os.Stat(storedDir); !os.IsNotExist(err) {
		t.Fatalf("archived song's folder still exists (%v)", err)
	}
}

// A server judges songs imported into its library by the importing client's cleanup rules, as it does
// for a server cleanup, and reports what it archived.
func TestServerBackendIngest(t *testing.T) {
	chart := "[ExpertKeyboard]\n{\n  0 = N 0 0\n}\n[HardKeyboard]\n{\n  0 = N 0 0\n}\n[MediumKeyboard]\n{\n  0 = N 0 0\n}\n"

	tests := []struct {
		name         string
		ignored      []string
		wantArchived bool
	}{
		{name: "keys checked", wantArchived: true},
		{name: "keys ignored", ignored: []string{"Keyboard"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			server, serverLib, client, mirror := newServerPair(t, false)

			settings := *client.settings.Load()
			settings.IdenticalNotesIgnored = tt.ignored
			client.settings.Store(&settings)

			source := filepath.Join(t.TempDir(), "Keys")
			writeChartSong(t, source, "[song]\nname = Keys\nartist = X\n", chart)

			result, err := client.ImportSongsToLibrary(ctx, mirror.ID, []string{source}, nil)
			if err != nil {
				t.Fatal(err)
			}

			if got := len(result.Archived) == 1 && result.Added == 0; got != tt.wantArchived {
				t.Fatalf("result = %+v, want archived %v", result, tt.wantArchived)
			}

			if _, archived := songCounts(t, server, serverLib.ID); (len(archived) == 1) != tt.wantArchived {
				t.Fatalf("server archived %d songs, want archived %v", len(archived), tt.wantArchived)
			}
		})
	}
}

// A full scan finds a local song that duplicates a synced server folder's copy, keeps the synced copy,
// and counts the server library's songs once, from the server's own scan.
func TestServerBackendScan(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)
	ini := "[song]\nname = Wall\nartist = Good Kid\n"

	writeSong(t, filepath.Join(serverLib.Path, "Wall"), ini)
	writeSong(t, filepath.Join(mirror.Path, "Wall"), ini)

	local := &model.Library{Name: "Local", Path: filepath.Join(t.TempDir(), "Local"), Type: model.LibraryLocal}
	writeSong(t, filepath.Join(local.Path, "Wall"), ini)

	if err := client.db.CommitWrite(ctx, func(tx domain.WriteTX) error { return tx.CreateLibrary(ctx, local) }); err != nil {
		t.Fatal(err)
	}

	if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{mirror.ID, local.ID} {
		if err := client.indexFolder(ctx, id); err != nil {
			t.Fatal(err)
		}
	}

	results, err := client.ScanLibrary(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	perLibrary := map[string]int{}
	for _, song := range results.ValidSongs {
		perLibrary[song.LibraryID]++
	}

	if perLibrary[local.ID] != 1 || perLibrary[mirror.ID] != 1 || len(results.ValidSongs) != 2 {
		t.Fatalf("valid songs per library = %v, want one local and one from the server's scan", perLibrary)
	}

	if len(results.SongsToArchive) != 1 || results.SongsToArchive[0].LibraryID != local.ID {
		t.Fatalf("songs to archive = %+v, want only the local duplicate", results.SongsToArchive)
	}

	if len(results.Unavailable) != 0 {
		t.Fatalf("unavailable = %v, want none", results.Unavailable)
	}
}

// A full cleanup skips a server it can't reach, as a full scan does; cleaning that library by name
// reports the failure.
func TestServerBackendCleanup(t *testing.T) {
	ctx := context.Background()
	_, _, client, mirror := newServerPair(t, false)

	takeServerOffline(t, client)

	if err := client.ExecuteCleanup(ctx, nil, nil); err != nil {
		t.Fatalf("full cleanup = %v, want the unreachable server skipped", err)
	}

	if err := client.ExecuteCleanup(ctx, []string{mirror.ID}, nil); err == nil {
		t.Fatal("cleaning the unreachable server's library succeeded, want an error")
	}
}

// Generating difficulties for a downloaded copy changes the server's song and the copy alike and records
// them on both rows; removing them takes them back out of both.
func TestServerBackendGenerateDifficulties(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)
	ini := "[song]\nname = Magnetic\nartist = ILLIT\n"

	for _, dir := range []string{filepath.Join(serverLib.Path, "Magnetic"), filepath.Join(mirror.Path, "Magnetic")} {
		writeChartSong(t, dir, ini, expertOnlyChart)
	}

	if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	if err := client.indexFolder(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	local, err := client.songRows(ctx, mirror.ID, nil)
	if err != nil || len(local) != 1 {
		t.Fatalf("local songs = %d (%v), want 1", len(local), err)
	}

	added, err := client.GenerateSongDifficulties(ctx, mirror.ID, local[0].ID)
	if err != nil || !slices.Equal(added, []string{"HardSingle", "MediumSingle", "EasySingle"}) {
		t.Fatalf("added = %v (%v), want every lower Single difficulty", added, err)
	}

	serverSongs, err := server.FindSongsByLibraryID(ctx, serverLib.ID, nil)
	if err != nil || len(serverSongs) != 1 {
		t.Fatalf("server songs = %d (%v), want 1", len(serverSongs), err)
	}

	local, err = client.songRows(ctx, mirror.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, song := range []*model.Song{serverSongs[0], local[0]} {
		if got := song.Instruments["Single"]; len(got) != 4 {
			t.Errorf("%s instruments = %v, want all four Single difficulties", song.Directory, got)
		}

		if !slices.Equal(song.Generated, []string{"HardSingle", "MediumSingle", "EasySingle"}) {
			t.Errorf("%s generated = %v, want every lower Single difficulty", song.Directory, song.Generated)
		}
	}

	if err = client.RemoveSongGeneratedDifficulties(ctx, mirror.ID, local[0].ID); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{serverSongs[0].Directory, local[0].Directory} {
		if data, err := os.ReadFile(filepath.Join(dir, "notes.chart")); err != nil || string(data) != expertOnlyChart {
			t.Errorf("%s chart after removing = %q (%v), want the original", dir, data, err)
		}
	}
}

// Library-wide generation on a server library reaches the server's songs and the synced copies.
func TestServerBackendGenerateAll(t *testing.T) {
	ctx := context.Background()
	server, serverLib, client, mirror := newServerPair(t, true)

	for _, root := range []string{serverLib.Path, mirror.Path} {
		writeExpertOnlySong(t, filepath.Join(root, "Magnetic"), "Magnetic")
	}

	writeExpertOnlySong(t, filepath.Join(serverLib.Path, "Tick-Tack"), "Tick-Tack")

	if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
		t.Fatal(err)
	}

	if err := client.indexFolder(ctx, mirror.ID); err != nil {
		t.Fatal(err)
	}

	count := func(s *Service, libraryID string) int {
		songs, err := s.songRows(ctx, libraryID, new(false))
		if err != nil {
			t.Fatal(err)
		}

		n := 0

		for _, song := range songs {
			if len(song.Generated) > 0 {
				n++
			}
		}

		return n
	}

	if err := client.GenerateLibraryDifficulties(ctx, mirror.ID, nil); err != nil {
		t.Fatal(err)
	}

	if server, local := count(server, serverLib.ID), count(client, mirror.ID); server != 2 || local != 1 {
		t.Fatalf("generated on server %d, locally %d; want 2 and 1", server, local)
	}

	if err := client.RemoveLibraryGeneratedDifficulties(ctx, mirror.ID, nil); err != nil {
		t.Fatal(err)
	}

	if server, local := count(server, serverLib.ID), count(client, mirror.ID); server != 0 || local != 0 {
		t.Errorf("generated after removing: server %d, locally %d; want none", server, local)
	}
}

func TestDiffServerLibraries(t *testing.T) {
	remote := func(id string, name string) *model.Library { return &model.Library{ID: id, Name: name} }
	row := func(serverID string, libraryID string, name string, path string) *model.Library {
		return &model.Library{ID: "row-" + libraryID, Name: name, Path: path, ServerID: serverID, ServerLibraryID: libraryID}
	}

	tests := []struct {
		name                              string
		remote                            []*model.Library
		local                             []*model.Library
		wantCreate, wantRename, wantPrune int
	}{
		{name: "new library", remote: []*model.Library{remote("a", "A")}, wantCreate: 1},
		{name: "renamed on the server", remote: []*model.Library{remote("a", "New")}, local: []*model.Library{row("srv", "a", "Old", "")}, wantRename: 1},
		{name: "dropped by the server", remote: []*model.Library{remote("b", "B")}, local: []*model.Library{row("srv", "a", "A", ""), row("srv", "b", "B", "")}, wantPrune: 1},
		{name: "a synced library is never pruned", remote: []*model.Library{remote("b", "B")}, local: []*model.Library{row("srv", "a", "A", "/songs"), row("srv", "b", "B", "")}},
		{name: "an empty response prunes nothing", local: []*model.Library{row("srv", "a", "A", "")}},
		{name: "another server's rows are ignored", remote: []*model.Library{remote("a", "A")}, local: []*model.Library{row("other", "a", "A", "")}, wantCreate: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diff := diffServerLibraries("srv", tt.remote, tt.local)
			if len(diff.create) != tt.wantCreate || len(diff.rename) != tt.wantRename || len(diff.prune) != tt.wantPrune {
				t.Errorf("diff = create %d, rename %d, prune %d; want %d, %d, %d",
					len(diff.create), len(diff.rename), len(diff.prune), tt.wantCreate, tt.wantRename, tt.wantPrune)
			}
		})
	}
}
