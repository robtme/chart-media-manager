package logic

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/model"
	"gopkg.in/ini.v1"
)

// Checking a remote library mustn't download its whole manifest only to discard it.
func TestCheckRemoteLibrary(t *testing.T) {
	s, _ := newTestService(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/version" {
			t.Errorf("unexpected request to %s", r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.0.0"}`))
	}))
	defer srv.Close()

	if err := s.CheckRemoteLibrary(context.Background(), srv.URL+"?token=tok"); err != nil {
		t.Fatal(err)
	}

	s.version = "2.0.0"
	if err := s.CheckRemoteLibrary(context.Background(), srv.URL+"?token=tok"); err == nil {
		t.Fatal("version mismatch not reported")
	}

	// A share URL under a reverse-proxy prefix keeps the prefix on every request.
	t.Run("share URL path prefix", func(t *testing.T) {
		s, _ := newTestService(t)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/cmm/version" {
				w.WriteHeader(http.StatusBadRequest)

				return
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"1.0.0"}`))
		}))
		defer srv.Close()

		if err := s.CheckRemoteLibrary(context.Background(), srv.URL+"/cmm/?token=tok"); err != nil {
			t.Fatal(err)
		}
	})
}

// A stopped sync stays registered until it unwinds, or a new sync could start and be unregistered by
// the stopped one's cleanup, leaving it unstoppable.
func TestStopSync(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()

	if err := s.StopSync("lib"); !errors.Is(err, model.ErrNoResult) {
		t.Fatalf("stopping an idle library = %v, want model.ErrNoResult", err)
	}

	syncCtx, done, err := s.startSync(ctx, "lib")
	if err != nil {
		t.Fatal(err)
	}

	if err = s.StopSync("lib"); err != nil || syncCtx.Err() == nil {
		t.Fatalf("stop: err %v, ctx err %v", err, syncCtx.Err())
	}

	if _, _, err = s.startSync(ctx, "lib"); err == nil {
		t.Fatal("a second sync started before the stopped one unwound")
	}

	done()

	if _, _, err = s.startSync(ctx, "lib"); err != nil {
		t.Fatalf("sync after the first unwound: %v", err)
	}
}

// zipOf returns a zip archive holding files (name to content).
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buf bytes.Buffer

	zw := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}

		_, _ = f.Write([]byte(content))
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// serveOrigin routes every https request from clients created afterwards to files (path to body),
// served as example.com, since origin links must be public https hosts.
func serveOrigin(t *testing.T, files map[string][]byte) {
	t.Helper()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	transport, _ := srv.Client().Transport.(*http.Transport)
	transport = transport.Clone()
	transport.DialContext = func(ctx context.Context, network string, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}

	// Clients clone the default transport when created, so this is the one way to route them here.
	original := http.DefaultTransport
	http.DefaultTransport = transport //nolint:reassign // See above.

	t.Cleanup(func() { http.DefaultTransport = original }) //nolint:reassign // Restores it.
}

// A share's song downloads from its origin and takes the owner's metadata and generated difficulties, so
// the next sync matches it, while keeping the origin's keys so it can be shared on. An origin this client
// can't use falls back to the share.
func TestOriginSource(t *testing.T) {
	serveOrigin(t, map[string][]byte{
		"/song.zip": zipOf(t, map[string]string{"Song/song.ini": "[song]\nname = Charter's Name\n", "Song/notes.chart": expertOnlyChart}),
		"/pack.zip": zipOf(t, map[string]string{"A/song.ini": "[song]\nname = A\n", "A/notes.chart": expertOnlyChart, "B/song.ini": "[song]\nname = B\n", "B/notes.chart": expertOnlyChart}),
		"/song.con": []byte("not a Clone Hero chart, so Onyx would have to convert it"),
	})

	s, _ := newTestService(t)

	// The owner generated difficulties; the local setting (off) mustn't matter.
	song := &model.Song{Name: "Owner's Name", Artist: "Artist", Generated: allGenerated, DownloadURL: "https://example.com/song.zip", DownloadHash: "abc", DownloadSource: model.SourceChorus}
	source := s.originSource(song, func(context.Context, string, io.Writer) error {
		t.Error("the share was used though the link works")

		return errors.New("unused")
	})
	dir := t.TempDir()

	if err := source.stage(context.Background(), dir); err != nil {
		t.Fatal(err)
	}

	if err := source.finish(dir); err != nil {
		t.Fatal(err)
	}

	cfg, err := ini.Load(filepath.Join(dir, "song.ini"))
	if err != nil {
		t.Fatal(err)
	}

	section := cfg.Section("song")
	for key, want := range map[string]string{"name": song.Name, "artist": song.Artist, downloadURLKey: song.DownloadURL, downloadHashKey: "abc", downloadSourceKey: string(model.SourceChorus)} {
		if got := iniValue(section, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}

	if got := generatedSections(section); !slices.Equal(got, allGenerated) {
		t.Errorf("generated %v, want the owner's %v", got, allGenerated)
	}

	shared := t.TempDir()
	writeExpertOnlySong(t, filepath.Join(shared, "Shared"), "Shared")

	var archived bytes.Buffer
	if err = archive.WriteTarZSTD(&archived, []string{filepath.Join(shared, "Shared")}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		link string
		name string
	}{
		{name: "dead link", link: "https://example.com/gone.zip"},
		{name: "pack", link: "https://example.com/pack.zip"},
		{name: "needs Onyx", link: "https://example.com/song.con"},
		{name: "not a public host", link: "http://127.0.0.1/song.zip"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			fallback := s.originSource(&model.Song{Name: "Shared", DownloadURL: tt.link}, func(_ context.Context, _ string, dst io.Writer) error {
				_, err := dst.Write(archived.Bytes())

				return err
			})

			if err := fallback.stage(context.Background(), dir); err != nil {
				t.Fatalf("stage = %v, want the share's copy", err)
			}

			if paths, _ := findSongINIs(dir); len(paths) != 1 || !fileExists(filepath.Join(dir, "notes.chart")) {
				t.Errorf("staged %v, want only the share's copy", paths)
			}
		})
	}
}

// Origin links come from the share, so only public https hosts are used.
func TestOriginURL(t *testing.T) {
	tests := []struct {
		link string
		name string
		want bool
	}{
		{name: "public https", link: "https://drive.google.com/file/d/x", want: true},
		{name: "plain http", link: "http://drive.google.com/file/d/x"},
		{name: "IPv4 loopback", link: "https://127.0.0.1/x"},
		{name: "IPv6 loopback", link: "https://[::1]/x"},
		{name: "localhost", link: "https://localhost/x"},
		{name: "mDNS host", link: "https://nas.local/x"},
		{name: "relative path", link: "/download/x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := originURL(&model.Song{DownloadURL: tt.link}) != ""; got != tt.want {
				t.Errorf("originURL(%q) accepted = %t, want %t", tt.link, got, tt.want)
			}
		})
	}
}

// Mirror hashes come from the share, so only real MD5s are used.
func TestHasMirror(t *testing.T) {
	tests := []struct {
		hash string
		name string
		want bool
	}{
		{name: "MD5", hash: "0123456789abcdef0123456789ABCDEF", want: true},
		{name: "path", hash: "../x?y="},
		{name: "too short", hash: "abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasMirror(&model.Song{DownloadSource: model.SourceChorus, DownloadHash: tt.hash}); got != tt.want {
				t.Errorf("hasMirror(%q) = %t, want %t", tt.hash, got, tt.want)
			}
		})
	}
}

// A copy of a song shared by link only has its generated difficulties matched to its owner's, never
// re-downloaded, unless the owner's copy came from another download; a song shared as a file is still
// replaced when its source charts more.
func TestPlanSync(t *testing.T) {
	s, _ := newTestService(t)

	expertOnly := map[string][]string{"Single": {"Expert"}}
	allDiffs := map[string][]string{"Single": {"Expert", "Hard", "Medium", "Easy"}}
	link := "https://example.test/song"

	local := []*model.Song{
		{Name: "Linked", Artist: "A", ChartHash: "old", Instruments: expertOnly, DownloadURL: link},
		{Name: "Same", Artist: "A", ChartHash: "same", Instruments: expertOnly, DownloadURL: link},
		{Name: "Edited", Artist: "A", ChartHash: "old", Instruments: expertOnly, DownloadURL: link},
		{Name: "Updated", Artist: "A", ChartHash: "old", Instruments: expertOnly, DownloadURL: link},
		{Name: "File", Artist: "A", ChartHash: "old", Instruments: expertOnly},
	}
	remote := []*model.Song{
		{Name: "Linked", Artist: "A", ChartHash: "new", Instruments: allDiffs, DownloadURL: link, Generated: allGenerated},
		{Name: "Same", Artist: "A", ChartHash: "same", Instruments: allDiffs, DownloadURL: link},
		// Edited by its owner: regenerating can't reproduce it, so it's left alone rather than redone every sync.
		{Name: "Edited", Artist: "A", ChartHash: "new", Instruments: allDiffs, DownloadURL: link},
		{Name: "Updated", Artist: "A", ChartHash: "new", Instruments: allDiffs, DownloadURL: link + "-v2"},
		{Name: "File", Artist: "A", ChartHash: "new", Instruments: allDiffs},
	}

	plan := s.planSync(remote, local, nil, true)

	if len(plan.differs) != 1 || plan.differs[0][0].Name != "Linked" {
		t.Errorf("differs = %v, want only Linked", plan.differs)
	}

	var outdated []string
	for _, song := range plan.outdated {
		outdated = append(outdated, song.Name)
	}

	if !slices.Equal(outdated, []string{"Updated", "File"}) || len(plan.download) != 2 {
		t.Errorf("outdated = %v, download = %d, want Updated and File replaced", outdated, len(plan.download))
	}

	// Without origin downloads, every copy is judged as a file again.
	if plan = s.planSync(remote, local, nil, false); len(plan.differs) != 0 || len(plan.outdated) != 5 {
		t.Errorf("without fromOrigin: differs = %d, outdated = %d, want 0 and 5", len(plan.differs), len(plan.outdated))
	}

	// A synced copy is replaced when its source gains difficulties, as when they're generated on the
	// server; a copy that gained them here instead is left alone, or every sync would replace it.
	t.Run("replaces copies missing difficulties", func(t *testing.T) {
		ctx := context.Background()
		server, serverLib, client, mirror := newServerPair(t, true)

		// Generation is off so the copy lacks the difficulties the server generates later.
		settings := *client.settings.Load()
		settings.GenerateDifficulties = false
		client.settings.Store(&settings)

		writeExpertOnlySong(t, filepath.Join(serverLib.Path, "Magnetic"), "Magnetic")
		writeExpertOnlySong(t, filepath.Join(serverLib.Path, "Tick-Tack"), "Tick-Tack")

		if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		downloads := func() []string {
			var songs []string

			if err := client.SyncLibrary(ctx, mirror.ID, false, func(_ int, _ int, song string) { songs = append(songs, song) }); err != nil {
				t.Fatal(err)
			}

			return songs
		}

		if got := downloads(); len(got) != 2 {
			t.Fatalf("first sync downloaded %v, want both songs", got)
		}

		serverSongs, err := server.songRows(ctx, serverLib.ID, new(false))
		if err != nil {
			t.Fatal(err)
		}

		for _, song := range serverSongs {
			if song.Name == "Magnetic" {
				if _, err = server.GenerateSongDifficulties(ctx, serverLib.ID, song.ID); err != nil {
					t.Fatal(err)
				}
			}
		}

		if got := downloads(); !slices.Equal(got, []string{"Magnetic"}) {
			t.Fatalf("second sync downloaded %v, want only Magnetic", got)
		}

		local, err := client.songRows(ctx, mirror.ID, new(false))
		if err != nil || len(local) != 2 {
			t.Fatalf("local songs = %d (%v), want 2 with no duplicate", len(local), err)
		}

		for _, song := range local {
			if want := song.Name == "Magnetic"; (len(song.Generated) > 0) != want {
				t.Errorf("%s generated = %v", song.Name, song.Generated)
			}
		}

		// Difficulties generated only here, as the ingest setting does, mustn't make every sync replace the copy.
		for _, song := range local {
			if song.Name == "Tick-Tack" {
				if _, err = client.generateSongDifficulties(ctx, mirror, song); err != nil {
					t.Fatal(err)
				}
			}
		}

		if got := downloads(); len(got) != 0 {
			t.Errorf("third sync downloaded %v, want nothing", got)
		}
	})
}

// A copy whose generated difficulties differ from its owner's is regenerated (or stripped) to match.
func TestMatchOwnerChart(t *testing.T) {
	ctx := context.Background()
	s, lib := newTestService(t)

	generatedDir := t.TempDir()
	writeExpertOnlySong(t, generatedDir, "Magnetic")

	if _, err := generateInDir(generatedDir); err != nil {
		t.Fatal(err)
	}

	generatedHash := chartHash(filepath.Join(generatedDir, "notes.chart"))

	writeExpertOnlySong(t, filepath.Join(lib.Path, "Magnetic"), "Magnetic")

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	plainHash := onlySong(t, s, lib.ID).ChartHash

	// The cases run in order: the copy is regenerated to match, then stripped back.
	tests := []struct {
		name  string
		owner *model.Song
	}{
		{name: "owner generated", owner: &model.Song{Generated: allGenerated, ChartHash: generatedHash}},
		{name: "owner did not generate", owner: &model.Song{ChartHash: plainHash}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s.matchOwnerChart(ctx, lib, onlySong(t, s, lib.ID), tt.owner)

			if got := onlySong(t, s, lib.ID); got.ChartHash != tt.owner.ChartHash || !slices.Equal(got.Generated, tt.owner.Generated) {
				t.Errorf("owner generated %v: copy has %v (hash match %t)", tt.owner.Generated, got.Generated, got.ChartHash == tt.owner.ChartHash)
			}
		})
	}
}

func TestIsPublicHTTPS(t *testing.T) {
	tests := []struct {
		link string
		name string
		want bool
	}{
		{name: "public host", link: "https://example.com/x", want: true},
		{name: "fully qualified host", link: "https://example.com./x", want: true},
		{name: "dotted IPv4", link: "https://127.0.0.1/x"},
		{name: "decimal IPv4", link: "https://2130706433/x"},
		{name: "hex IPv4", link: "https://0x7f000001/x"},
		{name: "hex dotted IPv4", link: "https://0x7f.0.0.1/x"},
		{name: "fully qualified localhost", link: "https://localhost./x"},
		{name: "plain http", link: "http://example.com/x"},
		{name: "digits in a label", link: "https://example.com1.io/", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isPublicHTTPS(tt.link); got != tt.want {
				t.Errorf("isPublicHTTPS(%q) = %t, want %t", tt.link, got, tt.want)
			}
		})
	}
}

// A stopped sync reports it, but only after handling the songs already in flight: a downloaded song's
// outdated copy is replaced even though the sync was stopped meanwhile.
func TestDownloadRemoteSongs(t *testing.T) {
	s, lib := newTestService(t)
	ctx, cancel := context.WithCancel(context.Background())

	t.Cleanup(cancel)

	writeSong(t, filepath.Join(lib.Path, "Old"), "[song]\nname = A\nartist = X\n")

	if err := s.IndexLibrary(ctx, lib.ID); err != nil {
		t.Fatal(err)
	}

	old, err := s.songRows(ctx, lib.ID, nil)
	if err != nil || len(old) != 1 {
		t.Fatalf("indexed %d songs (%v), want 1", len(old), err)
	}

	downloader := songDownloader{source: func(song *model.Song) ingestSource {
		return ingestSource{name: song.Name, stage: func(_ context.Context, dir string) error {
			cancel()

			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}

			return os.WriteFile(filepath.Join(dir, "song.ini"), []byte("[song]\nname = A\nartist = X\n"), 0o600)
		}}
	}}
	outdated := map[string]*model.Song{model.SongKey("X", "A", ""): old[0]}
	progress := 0

	err = s.downloadRemoteSongs(ctx, downloader, lib, []*model.Song{{Artist: "X", Name: "A"}}, outdated, func(int, int, string) { progress++ })
	if !errors.Is(err, context.Canceled) || progress != 1 {
		t.Fatalf("err = %v, progress = %d, want a stopped sync that counted the song in flight", err, progress)
	}

	if dirExists(old[0].Directory) {
		t.Error("the outdated copy stayed beside its replacement")
	}
}

func TestSyncLibrary(t *testing.T) {
	// A sync that would leave a library empty needs force: the catalog going missing mustn't delete it.
	t.Run("delete all", func(t *testing.T) {
		ctx := context.Background()
		server, serverLib, client, mirror := newServerPair(t, true)

		writeSong(t, filepath.Join(serverLib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")

		if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		if err := client.SyncLibrary(ctx, mirror.ID, false, nil); err != nil {
			t.Fatal(err)
		}

		if err := os.RemoveAll(filepath.Join(serverLib.Path, "Wall")); err != nil {
			t.Fatal(err)
		}

		if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		if err := client.SyncLibrary(ctx, mirror.ID, false, nil); !errors.Is(err, ErrSyncDeleteAll) {
			t.Fatalf("sync of an empty catalog: err = %v, want ErrSyncDeleteAll", err)
		}

		local, err := client.songRows(ctx, mirror.ID, nil)
		if err != nil || len(local) != 1 || !dirExists(local[0].Directory) {
			t.Fatalf("local songs = %v (%v), want the copy kept on disk", songNames(local), err)
		}
	})

	// A server library syncs over the admin API, with no share URL or sharing turned on.
	t.Run("server library", func(t *testing.T) {
		ctx := context.Background()
		server, serverLib, client, mirror := newServerPair(t, true)

		writeSong(t, filepath.Join(serverLib.Path, "Wall"), "[song]\nname = Wall\nartist = Good Kid\n")
		writeSong(t, filepath.Join(serverLib.Path, "Rift"), "[song]\nname = Rift\nartist = Good Kid\n")

		if err := server.IndexLibrary(ctx, serverLib.ID); err != nil {
			t.Fatal(err)
		}

		if err := client.SyncLibrary(ctx, mirror.ID, false, nil); err != nil {
			t.Fatal(err)
		}

		local, err := client.songRows(ctx, mirror.ID, nil)
		if err != nil || strings.Join(songNames(local), ",") != "Rift,Wall" {
			t.Fatalf("synced songs = %v (%v), want Rift and Wall", songNames(local), err)
		}

		for _, song := range local {
			if _, err = os.Stat(filepath.Join(song.Directory, "song.ini")); err != nil {
				t.Fatalf("%s isn't on disk: %v", song.Name, err)
			}
		}
	})
}

func TestDownloadRemoteSong(t *testing.T) {
	ctx := context.Background()
	_, _, client, mirror := newServerPair(t, true)

	_, done, err := client.startSync(ctx, mirror.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer done()

	if err = client.DownloadRemoteSong(ctx, mirror.ID, &model.Song{Name: "Wall"}); err == nil || !strings.Contains(err.Error(), "sync already in progress") {
		t.Fatalf("download during a sync = %v, want it refused", err)
	}
}
