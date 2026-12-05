package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

type tarEntry struct {
	name     string
	body     string
	linkname string
	mode     int64
	typeflag byte
}

type zipEntry struct {
	name string
	body string
	mode os.FileMode
}

func buildTar(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()

	var buf bytes.Buffer

	tw := tar.NewWriter(&buf)

	for _, e := range entries {
		header := &tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.body)), Typeflag: e.typeflag, Linkname: e.linkname}
		if header.Typeflag == 0 {
			header.Typeflag = tar.TypeReg
		}

		if header.Typeflag != tar.TypeReg {
			header.Size = 0
		}

		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}

		if header.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// buildZIP deflates every entry, as zip.Writer.Create does, so a large body stays small until extracted.
func buildZIP(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()

	var buf bytes.Buffer

	zw := zip.NewWriter(&buf)

	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			header.SetMode(e.mode)
		}

		w, err := zw.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}

		if _, err = w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func gzipWrap(t *testing.T, data []byte) []byte {
	t.Helper()

	var buf bytes.Buffer

	gw := gzip.NewWriter(&buf)

	if _, err := gw.Write(data); err != nil {
		t.Fatal(err)
	}

	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// serverTar builds a one-file tarball header field by field, the way the server's hand-rolled tarWriter did.
func serverTar(name string, body string) []byte {
	header := make([]byte, 512)
	copy(header[0:100], name)
	copy(header[100:108], "0000644 ")
	copy(header[108:116], "0000000 ")
	copy(header[116:124], "0000000 ")
	copy(header[124:136], fmt.Sprintf("%011o ", len(body)))
	copy(header[136:148], "00000000000 ")
	copy(header[148:156], "        ")
	header[156] = '0'

	checksum := int64(0)

	for i := range 512 {
		checksum += int64(header[i])
	}

	copy(header[148:156], fmt.Sprintf("%06o\x00 ", checksum))

	data := slices.Concat(header, []byte(body))

	// Pad the body to a whole block.
	if padding := 512 - (len(body) % 512); padding > 0 && padding < 512 {
		data = append(data, make([]byte, padding)...)
	}

	// End marker.
	return append(data, make([]byte, 1024)...)
}

func zstdWrap(t *testing.T, data []byte, opts ...zstd.EOption) []byte {
	t.Helper()

	var buf bytes.Buffer

	zw, err := zstd.NewWriter(&buf, opts...)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = zw.Write(data); err != nil {
		t.Fatal(err)
	}

	if err = zw.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func extractedErrorIs(target error) func(*testing.T, string, error) {
	return func(t *testing.T, _ string, err error) {
		t.Helper()

		if !errors.Is(err, target) {
			t.Errorf("err = %v, want %v", err, target)
		}
	}
}

func extractedFiles(files map[string]string) func(*testing.T, string, error) {
	return func(t *testing.T, dest string, err error) {
		t.Helper()

		if err != nil {
			t.Fatalf("extractBytes: %v", err)
		}

		for name, want := range files {
			got, err := os.ReadFile(filepath.Join(dest, name))
			if err != nil || string(got) != want {
				t.Errorf("%s = %q (err %v), want %q", name, got, err, want)
			}
		}
	}
}

func TestWriteTarZSTD(t *testing.T) {
	// Build a source directory holding a song folder plus a loose file.
	srcDir := t.TempDir()
	var err error

	songDir := filepath.Join(srcDir, "Artist - Song")
	if err = os.MkdirAll(songDir, 0o750); err != nil {
		t.Fatalf("mkdir song: %v", err)
	}

	if err = os.WriteFile(filepath.Join(songDir, "song.ini"), []byte("[song]\nname = Song"), 0o600); err != nil {
		t.Fatalf("write song.ini: %v", err)
	}

	looseFile := filepath.Join(srcDir, "notes.txt")
	if err = os.WriteFile(looseFile, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write loose file: %v", err)
	}

	var buf bytes.Buffer
	if err = WriteTarZSTD(&buf, []string{songDir, looseFile}); err != nil {
		t.Fatalf("WriteTarZSTD: %v", err)
	}

	data := buf.Bytes()

	if detectFormat(data) != formatZSTD {
		t.Fatalf("output is not zstd-compressed")
	}

	// Round-trip: extracting the archive should reproduce the packed files.
	destDir := t.TempDir()

	if err = extractBytes(data, destDir); err != nil {
		t.Fatalf("extractBytes: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(destDir, "Artist - Song", "song.ini"))
	if err != nil {
		t.Fatalf("read extracted song.ini: %v", err)
	}

	if want := "[song]\nname = Song"; string(got) != want {
		t.Errorf("song.ini = %q, want %q", string(got), want)
	}

	if _, err = os.Stat(filepath.Join(destDir, "notes.txt")); err != nil {
		t.Errorf("loose file missing after round-trip: %v", err)
	}

	// The sharer's account details are not packed.
	decoder, err := zstd.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer decoder.Close()

	tr := tar.NewReader(decoder)

	for {
		header, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}

		if nextErr != nil {
			t.Fatal(nextErr)
		}

		if header.Uid != 0 || header.Gid != 0 || header.Uname != "" || header.Gname != "" {
			t.Errorf("%s carries owner %d:%d %q:%q", header.Name, header.Uid, header.Gid, header.Uname, header.Gname)
		}
	}
}

func TestExtract(t *testing.T) {
	big := strings.Repeat("x", 2<<20)

	tests := []struct {
		setup func(t *testing.T, dest string)
		check func(t *testing.T, dest string, err error)
		name  string
		body  []byte
		limit int64
	}{
		{name: "empty input", body: []byte{}, check: extractedErrorIs(errEmptyArchive)},
		{name: "zero blocks", body: make([]byte, 1024), check: extractedErrorIs(errEmptyArchive)},
		{
			// The mock decodes as an SNG with no files, so reaching the SNG decoder through the zstd layer
			// shows up as an empty archive rather than an unknown format.
			name:  "zstd SNG",
			body:  zstdWrap(t, append([]byte("SNGPKG"), make([]byte, 100)...)),
			check: extractedErrorIs(errEmptyArchive),
		},
		{
			name:  "tar.zst",
			body:  zstdWrap(t, buildTar(t, tarEntry{name: "test.txt", body: "hello", mode: 0o600})),
			check: extractedFiles(map[string]string{"test.txt": "hello"}),
		},
		{
			name: "tar.zst with several files",
			body: zstdWrap(t, buildTar(t,
				tarEntry{name: "test1.txt", body: "hello world", mode: 0o644},
				tarEntry{name: "test2.txt", body: "this is a second file", mode: 0o644},
			), zstd.WithEncoderLevel(zstd.SpeedFastest)),
			check: extractedFiles(map[string]string{"test1.txt": "hello world", "test2.txt": "this is a second file"}),
		},
		{
			name:  "tar.zst from the server's tar writer",
			body:  zstdWrap(t, serverTar("test-server.txt", "hello-server")),
			check: extractedFiles(map[string]string{"test-server.txt": "hello-server"}),
		},
		{
			name:  "tar.gz",
			body:  gzipWrap(t, buildTar(t, tarEntry{name: "gzip.txt", body: "gzip content", mode: 0o600})),
			check: extractedFiles(map[string]string{"gzip.txt": "gzip content"}),
		},
		{
			name: "zstd without a tarball inside",
			body: zstdWrap(t, []byte("this is just a zstd file, not a tarball")),
			check: func(t *testing.T, _ string, err error) {
				if err == nil {
					t.Error("Extract succeeded for a zstd file holding no tarball")
				}
			},
		},
		{
			// The size cap applies to bytes written, not an in-memory ReadAll of each compressed layer.
			name:  "streamed tar.zst over the size budget",
			body:  zstdWrap(t, buildTar(t, tarEntry{name: "big.bin", body: big})),
			limit: 1 << 20,
			check: extractedErrorIs(errSizeLimit),
		},
		{
			name:  "spooled zip.zst over the size budget",
			body:  zstdWrap(t, buildZIP(t, zipEntry{name: "big.bin", body: big})),
			limit: 1 << 20,
			check: extractedErrorIs(errSizeLimit),
		},
		{
			name: "too many compression layers",
			body: zstdWrap(t, zstdWrap(t, zstdWrap(t, buildTar(t, tarEntry{name: "a.txt", body: "a"})))),
			check: func(t *testing.T, _ string, err error) {
				if err == nil || !strings.Contains(err.Error(), "nested") {
					t.Fatalf("err = %v, want a nesting error", err)
				}
			},
		},
		{
			name: "tar modes are normalized and links skipped",
			body: buildTar(t,
				tarEntry{name: "write-only.txt", body: "a", mode: 0o200},
				tarEntry{name: "setuid.sh", body: "b", mode: 0o4777},
				tarEntry{name: "link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"},
				tarEntry{name: "hard", typeflag: tar.TypeLink, linkname: "setuid.sh"},
			),
			check: func(t *testing.T, dest string, err error) {
				if err != nil {
					t.Fatal(err)
				}

				for _, name := range []string{"write-only.txt", "setuid.sh"} {
					info, err := os.Stat(filepath.Join(dest, name))
					if err != nil {
						t.Fatal(err)
					}

					if runtime.GOOS != "windows" && info.Mode() != 0o644 {
						t.Errorf("%s mode = %v, want -rw-r--r--", name, info.Mode())
					}
				}

				for _, name := range []string{"link", "hard"} {
					if _, err = os.Lstat(filepath.Join(dest, name)); err == nil {
						t.Errorf("link entry %s was created", name)
					}
				}
			},
		},
		{
			name: "zip symlinks are skipped",
			body: buildZIP(t,
				zipEntry{name: "link", body: "/etc/passwd", mode: os.ModeSymlink | 0o777},
				zipEntry{name: "song.ini", body: "[song]"},
			),
			check: func(t *testing.T, dest string, err error) {
				if err != nil {
					t.Fatal(err)
				}

				if _, err = os.Lstat(filepath.Join(dest, "link")); err == nil {
					t.Error("zip symlink entry was written")
				}
			},
		},
		{
			name: "writes stay inside the destination",
			body: buildTar(t,
				tarEntry{name: "../escape.txt", body: "x"},
				tarEntry{name: "/abs/file.txt", body: "x"},
				tarEntry{name: "..notes.chart", body: "x"},
				tarEntry{name: "escape/pwned.txt", body: "x"},
			),
			// A pre-existing symlink in the destination must not be followed out of it.
			setup: func(t *testing.T, dest string) {
				outside := filepath.Join(filepath.Dir(dest), "outside")

				for _, dir := range []string{dest, outside} {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
				}

				if err := os.Symlink(outside, filepath.Join(dest, "escape")); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, dest string, _ error) {
				parent := filepath.Dir(dest)

				if entries, _ := os.ReadDir(filepath.Join(parent, "outside")); len(entries) > 0 {
					t.Fatalf("extraction wrote outside the destination: %v", entries)
				}

				if _, err := os.Stat(filepath.Join(parent, "escape.txt")); err == nil {
					t.Fatal("../ entry escaped the destination")
				}

				for _, name := range []string{"abs/file.txt", "..notes.chart"} {
					if _, err := os.Stat(filepath.Join(dest, name)); err != nil {
						t.Errorf("legitimate entry %s missing: %v", name, err)
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.limit > 0 {
				limit := maxDecompressedSize
				maxDecompressedSize = tt.limit

				t.Cleanup(func() { maxDecompressedSize = limit })
			}

			dest := filepath.Join(t.TempDir(), "dest")
			if tt.setup != nil {
				tt.setup(t, dest)
			}

			tt.check(t, dest, extractBytes(tt.body, dest))
		})
	}
}

func TestExtractOrSave(t *testing.T) {
	rb3 := append([]byte{0x43, 0x4F, 0x4E, 0x20, 0x01, 0xA8, 0x09, 0x12}, make([]byte, 32)...)
	song := buildTar(t, tarEntry{name: "notes.chart", body: "chart"})

	tests := []struct {
		name      string
		body      []byte
		wantFile  string
		wantErr   bool
		wantEmpty bool
	}{
		{name: "archive is extracted", body: song, wantFile: "notes.chart"},
		{name: "RB3 package is saved whole", body: rb3, wantFile: "Song.rb3"},
		{name: "unknown data is saved whole", body: []byte("not an archive at all"), wantFile: "Song.rb3"},
		{name: "tiny body is rejected", body: []byte("x"), wantErr: true},
		// The good entry is written before the bad one fails; the failure surfaces and nothing is left.
		{name: "partial extraction is removed", body: partialZip(t), wantErr: true, wantEmpty: true},
		// A tar has no magic, but a tar that fails after its header parsed is damaged, not unknown data.
		{name: "truncated tar is an error", body: buildTar(t, tarEntry{name: "notes.chart", body: strings.Repeat("x", 600)})[:700], wantErr: true, wantEmpty: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "upload")
			if err := os.WriteFile(path, tt.body, 0o600); err != nil {
				t.Fatal(err)
			}

			destDir := t.TempDir()

			err := ExtractOrSaveFile(path, destDir, "Song.rb3")
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantFile != "" {
				if _, err = os.Stat(filepath.Join(destDir, tt.wantFile)); err != nil {
					t.Fatalf("missing %s: %v", tt.wantFile, err)
				}
			}

			if entries, _ := os.ReadDir(destDir); tt.wantEmpty && len(entries) != 0 {
				t.Fatalf("destDir holds %v, want nothing", entries)
			}
		})
	}
}

// partialZip returns a zip whose first entry extracts and whose second is corrupt.
func partialZip(t *testing.T) []byte {
	t.Helper()

	var buf bytes.Buffer

	zw := zip.NewWriter(&buf)
	for _, name := range []string{"notes.chart", "song.ogg"} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}

		if _, err = w.Write([]byte("data for " + name)); err != nil {
			t.Fatal(err)
		}
	}

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	data := buf.Bytes()
	// Corrupt the second entry's stored bytes so its CRC check fails.
	data[bytes.LastIndex(data, []byte("data for song.ogg"))] ^= 0xFF

	return data
}

func TestLiftDirectory(t *testing.T) {
	tests := []struct {
		files   map[string]string
		name    string
		dirs    []string
		present []string
		absent  []string
	}{
		{
			name:    "lone folder is lifted",
			files:   map[string]string{"NestedFolder/song.ini": "some content"},
			present: []string{"song.ini"},
			absent:  []string{"NestedFolder"},
		},
		{
			name:    "several entries stay put",
			dirs:    []string{"Folder1", "Folder2"},
			present: []string{"Folder1"},
		},
		{
			// A staging name built from the folder name would exceed the 255 byte name limit.
			name:    "folder with a long name is lifted",
			files:   map[string]string{strings.Repeat("a", 250) + "/song.ini": "[song]"},
			present: []string{"song.ini"},
		},
		{
			name:    "lone file stays put",
			files:   map[string]string{"file.txt": "hi"},
			present: []string{"file.txt"},
		},
		{
			// A pack nesting the song in a folder of the same name must still lift ("file exists").
			name:    "folder holding a same-name child",
			files:   map[string]string{"Song/Song/notes.chart": "x", "Song/song.ini": "[song]", "__MACOSX/._junk": "x"},
			present: []string{"Song/notes.chart", "song.ini"},
			absent:  []string{"__MACOSX"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			for _, sub := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
					t.Fatal(err)
				}
			}

			writeFiles(t, dir, tt.files)

			if err := liftDirectory(dir); err != nil {
				t.Fatalf("liftDirectory: %v", err)
			}

			for _, name := range tt.present {
				if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
					t.Errorf("%s missing after lift: %v", name, err)
				}
			}

			for _, name := range tt.absent {
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					t.Errorf("%s left behind after lift", name)
				}
			}
		})
	}
}

// A downloaded folder lands where extracting a zip of it would: a lone top-level folder is lifted,
// and an empty folder is an error.
func TestExtractDir(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
		err   error
	}{
		{name: "lone folder is lifted", files: map[string]string{"Song/song.ini": "[song]"}, want: "song.ini"},
		{name: "single archive is unpacked", files: map[string]string{"pack.zip": string(buildZIP(t, zipEntry{name: "Song/song.ini", body: "[song]"}))}, want: "song.ini"},
		{name: "several loose files are moved as they are", files: map[string]string{"song.ini": "[song]", "notes.chart": "[Song]\n{\n}\n", "song.ogg": "audio"}, want: "song.ogg"},
		{name: "lone non-archive file is saved whole", files: map[string]string{"notes.chart": "[Song]\n{\n}\n"}, want: "notes.chart"},
		{name: "empty folder", err: errEmptyArchive},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			destDir := t.TempDir()
			dir := filepath.Join(destDir, ".download")

			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}

			writeFiles(t, dir, tt.files)

			if err := ExtractDir(dir, destDir); !errors.Is(err, tt.err) {
				t.Fatalf("ExtractDir() = %v, want %v", err, tt.err)
			}

			if tt.want == "" {
				return
			}

			if _, err := os.Stat(filepath.Join(destDir, tt.want)); err != nil {
				t.Errorf("%s missing from destDir: %v", tt.want, err)
			}
		})
	}
}

func TestLocalName(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   string
		wantOK bool
	}{
		{name: "plain name", input: "song.ini", want: "song.ini", wantOK: true},
		{name: "backslashes become folders", input: `Song\notes.chart`, want: filepath.Join("Song", "notes.chart"), wantOK: true},
		{name: "invalid UTF-8 is replaced", input: "Caf\xe9.ogg", want: "Caf_.ogg", wantOK: true},
		{name: "parent folder is rejected", input: "../escape.txt"},
		{name: "empty name is rejected", input: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := localName(tt.input)
			if ok != tt.wantOK || (ok && got != tt.want) {
				t.Errorf("localName(%q) = %q, %v, want %q, %v", tt.input, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// extractBytes extracts an in-memory archive into destDir.
// writeFiles creates each file under dir, with its parent folders.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, body := range files {
		path := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func extractBytes(body []byte, destDir string) error {
	return extractAt(bytes.NewReader(body), int64(len(body)), destDir)
}
