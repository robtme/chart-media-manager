// Package archive extracts song packs (zip, rar, 7z, tar, sng, and gzip/bzip2/xz/zstd wrappers around
// them) and builds the tar.zst bundles CMM instances exchange.
//
// Extraction is safe against hostile input: every entry is written through an os.Root, so no name,
// absolute path or symlink can escape destDir; links and other special entries are skipped; files get
// a fixed mode; and all bytes written to disk, including spooled intermediate layers, share one
// size budget, so a decompression bomb fails instead of filling memory or disk.
package archive

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/klauspost/compress/zstd"
	"github.com/nwaples/rardecode/v2"
	"github.com/robtme/chart-media-manager/pkg/sng"
	"github.com/ulikunitz/xz"
)

// DirMode and FileMode are the fixed modes of extracted entries, so an archive can't plant setuid or
// world-writable files.
const (
	DirMode  = 0o755
	FileMode = 0o644
)

const (
	// headerSize is enough leading bytes to tell every supported format apart.
	headerSize = 8

	// liftStagingName is where liftDirectory steps a folder aside; fixed so a long folder name can't
	// exceed the filesystem's name limit.
	liftStagingName = ".cmm-lift"

	// maxNesting is how many compression layers may wrap an archive (e.g. tar inside zstd inside gzip).
	maxNesting = 2

	// maxRARDictionarySize bounds the memory a RAR's declared dictionary may claim; the default is 4 GiB,
	// which a tiny crafted archive can demand.
	maxRARDictionarySize = 256 << 20 // 256 MiB.

	// maxSNGSize bounds how much of an sng package is held in memory to decode it.
	maxSNGSize = 512 << 20 // 512 MiB.
)

// The format names detectFormat reports.
const (
	format7z    = "7z"
	formatBZIP2 = "bzip2"
	formatGZIP  = "gzip"
	formatRAR   = "rar"
	formatRB3   = "rb3"
	formatSNG   = "sng"
	formatXZ    = "xz"
	formatZIP   = "zip"
	formatZSTD  = "zstd"
)

// formats maps magic bytes to a format name. Tar has no reliable magic, so it's the fallback.
var formats = []struct {
	name  string
	magic []byte
}{
	{format7z, []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C}},
	{formatBZIP2, []byte{0x42, 0x5A, 0x68}},
	{formatGZIP, []byte{0x1F, 0x8B, 0x08}},
	{formatRAR, []byte{0x52, 0x61, 0x72, 0x21}},
	{formatRB3, []byte{0x43, 0x4F, 0x4E, 0x20, 0x01, 0xA8, 0x09, 0x12}}, // An Xbox 360 "CON " package.
	{formatSNG, []byte{0x53, 0x4E, 0x47, 0x50, 0x4B, 0x47}},
	{formatXZ, []byte{0xFD, 0x37, 0x7A, 0x58, 0x5A, 0x00}},
	{formatZIP, []byte("PK\x03\x04")},
	{formatZIP, []byte("PK\x05\x06")},
	{formatZIP, []byte("PK\x07\x08")},
	{formatZSTD, []byte{0x28, 0xB5, 0x2F, 0xFD}},
}

var (
	errEmptyArchive  = errors.New("archive contains no files")
	errSizeLimit     = errors.New("decompressed data exceeds the size limit")
	errTarHeader     = errors.New("read next tar header")
	errUnknownFormat = errors.New("unknown archive format")
)

// maxDecompressedSize bounds the total bytes an extraction may write to disk. A var so tests can
// exercise the limit without writing gigabytes.
var maxDecompressedSize int64 = 4 << 30 // 4 GiB.

// ExtractDir moves a folder of downloaded files into destDir where extracting an archive of them would
// put them, lifting a lone top-level folder's contents. A folder holding a single file is handled as
// ExtractOrSaveFile does. dir must be on destDir's filesystem, since its entries are renamed.
func ExtractDir(dir string, destDir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read directory: %w", err)
	}

	if len(entries) == 0 {
		return errEmptyArchive
	}

	// A folder holding one file is that download itself, so it extracts or saves like any single file.
	if len(entries) == 1 && entries[0].Type().IsRegular() {
		return ExtractOrSaveFile(filepath.Join(dir, entries[0].Name()), destDir, entries[0].Name())
	}

	if err = liftDirectory(dir); err != nil {
		return err
	}

	return moveEntries(dir, destDir)
}

// ExtractFile extracts the archive at path into destDir, then lifts a lone top-level folder's contents into it.
func ExtractFile(path string, destDir string) error {
	return withFile(path, func(r io.ReaderAt, size int64) error { return extractAt(r, size, destDir) })
}

// ExtractOrSaveFile extracts the archive at path into destDir, or saves it there whole as name when it
// can't be extracted. RB3 packages are always saved whole, since Onyx converts them as they are.
func ExtractOrSaveFile(path string, destDir string, name string) error {
	return withFile(path, func(r io.ReaderAt, size int64) error { return extractOrSave(r, size, destDir, name) })
}

// WriteFile streams src into dest, creating its directory.
func WriteFile(dest string, src io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(dest), DirMode); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	dst, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, FileMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dest, err)
	}

	if _, err = io.Copy(dst, src); err != nil {
		return errors.Join(fmt.Errorf("save %s: %w", dest, err), dst.Close())
	}

	if err = dst.Close(); err != nil {
		return fmt.Errorf("close %s: %w", dest, err)
	}

	return nil
}

// WriteTarZSTD streams the given files and directories to w as a tar.zst archive. Directories are
// walked recursively and stored under their base name; loose files are stored at the archive root.
// Only regular files are included, so a symlink can't pull in anything from outside the song.
func WriteTarZSTD(w io.Writer, paths []string) error {
	encoder, err := zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return fmt.Errorf("create zstd encoder: %w", err)
	}

	tw := tar.NewWriter(encoder)

	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil {
			return errors.Join(fmt.Errorf("stat %q: %w", p, err), encoder.Close())
		}

		switch {
		case info.IsDir():
			err = addDirToTar(tw, p)
		case info.Mode().IsRegular():
			err = addFileToTar(tw, p, filepath.Base(p), info)
		}

		if err != nil {
			return errors.Join(err, encoder.Close())
		}
	}

	if err = tw.Close(); err != nil {
		return errors.Join(fmt.Errorf("finalize tar: %w", err), encoder.Close())
	}

	if err = encoder.Close(); err != nil {
		return fmt.Errorf("finalize zstd: %w", err)
	}

	return nil
}

// extractor writes one archive's entries under root, drawing every written byte from a shared budget.
type extractor struct {
	budget int64
	files  int
	root   *os.Root
}

// extract extracts the archive in r by its detected format; depth counts the compression layers entered.
func (x *extractor) extract(r io.ReaderAt, size int64, depth int) error {
	head := make([]byte, headerSize)
	n, _ := r.ReadAt(head, 0)
	head = head[:n]

	switch format := detectFormat(head); format {
	case formatSNG:
		return x.extractSNG(io.NewSectionReader(r, 0, size))
	case formatZIP:
		return x.extractZIP(r, size)
	case formatRAR:
		return x.extractRAR(io.NewSectionReader(r, 0, size))
	case format7z:
		return x.extract7z(r, size)
	case formatBZIP2, formatGZIP, formatXZ, formatZSTD:
		return x.extractCompressed(io.NewSectionReader(r, 0, size), format, depth)
	default:
		if err := x.extractTar(io.NewSectionReader(r, 0, size)); err != nil {
			// Only a failure before any file was written means the data is not a tar at all.
			if x.files == 0 && errors.Is(err, errTarHeader) {
				return fmt.Errorf("%w (magic: % x): %w", errUnknownFormat, head, err)
			}

			return err
		}

		return nil
	}
}

func (x *extractor) extract7z(r io.ReaderAt, size int64) error {
	reader, err := sevenzip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("create 7z reader: %w", err)
	}

	for _, f := range reader.File {
		if !f.Mode().IsRegular() {
			continue
		}

		if err = x.writeOpened(f.Name, f.Open); err != nil {
			return err
		}
	}

	return nil
}

// extractCompressed unwraps one compression layer. A tarball inside streams straight to disk; any
// other format needs random access, so the layer is spooled to a temp file first.
func (x *extractor) extractCompressed(src io.Reader, format string, depth int) error {
	if depth >= maxNesting {
		return fmt.Errorf("archive nested more than %d compression layers", maxNesting)
	}

	decompressed, closeFn, err := decompressor(src, format)
	if err != nil {
		return err
	}
	defer closeFn()

	buffered := bufio.NewReader(decompressed)

	head, err := buffered.Peek(headerSize)
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read %s stream: %w", format, err)
	}

	if detectFormat(head) == "" {
		return x.extractTar(buffered)
	}

	// Spooled on the destination's disk: the system temp dir is often a small, RAM-backed tmpfs. It's
	// removed before extraction returns, so it never counts as an entry.
	spool, err := os.CreateTemp(x.root.Name(), ".cmm-spool-*")
	if err != nil {
		return fmt.Errorf("create spool file: %w", err)
	}

	defer func() {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
	}()

	before := x.budget

	if err = budgetedCopy(spool, buffered, &x.budget); err != nil {
		return fmt.Errorf("decompress %s: %w", format, err)
	}

	// The spool occupies disk while its entries are extracted, so it stays charged until it's removed.
	size := before - x.budget
	err = x.extract(spool, size, depth+1)
	x.budget += size

	return err
}

func (x *extractor) extractRAR(r io.Reader) error {
	rarReader, err := rardecode.NewReader(r, rardecode.MaxDictionarySize(maxRARDictionarySize))
	if err != nil {
		return fmt.Errorf("create rar reader: %w", err)
	}

	for {
		header, err := rarReader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read next rar header: %w", err)
		}

		if header.IsDir || !header.Mode().IsRegular() {
			continue
		}

		if err = x.writeEntry(header.Name, rarReader); err != nil {
			return err
		}
	}
}

// extractSNG decodes in memory, so it reads no more than the remaining budget or maxSNGSize; decoding
// can't outgrow that.
func (x *extractor) extractSNG(r io.Reader) error {
	limit := min(x.budget, maxSNGSize)

	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return fmt.Errorf("read sng: %w", err)
	}

	if int64(len(data)) > limit {
		return errSizeLimit
	}

	decoded, err := sng.Decode(data)
	if err != nil {
		return fmt.Errorf("decode sng: %w", err)
	}

	for _, file := range decoded.Files {
		if err = x.writeEntry(file.Name, bytes.NewReader(file.Data)); err != nil {
			return err
		}
	}

	if len(decoded.Metadata) > 0 {
		return x.writeEntry("song.ini", bytes.NewReader(decoded.INI()))
	}

	return nil
}

func (x *extractor) extractTar(r io.Reader) error {
	tr := tar.NewReader(r)

	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("%w: %w", errTarHeader, err)
		}

		// Links and devices are skipped so an entry can't redirect a later write outside destDir.
		if header.Typeflag != tar.TypeReg {
			continue
		}

		if err = x.writeEntry(header.Name, tr); err != nil {
			return err
		}
	}
}

func (x *extractor) extractZIP(r io.ReaderAt, size int64) error {
	zipReader, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("create zip reader: %w", err)
	}

	for _, f := range zipReader.File {
		if !f.Mode().IsRegular() {
			continue
		}

		if err = x.writeOpened(f.Name, f.Open); err != nil {
			return err
		}
	}

	return nil
}

// writeEntry writes one file under the root with a fixed mode. Names that aren't local paths are
// skipped; os.Root additionally rejects anything that would resolve outside destDir via a symlink.
func (x *extractor) writeEntry(name string, src io.Reader) error {
	local, ok := localName(name)
	if !ok {
		return nil
	}

	if dir := filepath.Dir(local); dir != "." {
		if err := x.root.MkdirAll(dir, DirMode); err != nil {
			return fmt.Errorf("create directory for %s: %w", local, err)
		}
	}

	dst, err := x.root.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, FileMode)
	if err != nil {
		return fmt.Errorf("open extracted file: %w", err)
	}

	if err = budgetedCopy(dst, src, &x.budget); err != nil {
		return errors.Join(err, dst.Close())
	}

	if err = dst.Close(); err != nil {
		return fmt.Errorf("close extracted file: %w", err)
	}

	x.files++

	return nil
}

// writeOpened opens the archived file name and writes it under the root.
func (x *extractor) writeOpened(name string, open func() (io.ReadCloser, error)) error {
	src, err := open()
	if err != nil {
		return fmt.Errorf("open archived file: %w", err)
	}
	defer src.Close()

	return x.writeEntry(name, src)
}

// addDirToTar walks dir and writes each regular file into tw under dir's base name.
func addDirToTar(tw *tar.Writer, dir string) error {
	base := filepath.Base(dir)

	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk %q: %w", p, walkErr)
		}

		if !d.Type().IsRegular() {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %q: %w", p, err)
		}

		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return fmt.Errorf("resolve relative path: %w", err)
		}

		return addFileToTar(tw, p, filepath.Join(base, rel), info)
	}); err != nil {
		return fmt.Errorf("walk dir %q: %w", dir, err)
	}

	return nil
}

// addFileToTar writes the file at p into tw under the given archive name.
func addFileToTar(tw *tar.Writer, p string, name string, info fs.FileInfo) error {
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return fmt.Errorf("create tar header: %w", err)
	}

	header.Name = filepath.ToSlash(name)
	// The sharer's account details stay out of a bundle that is sent to other machines.
	header.Uid, header.Gid, header.Uname, header.Gname = 0, 0, "", ""

	if err = tw.WriteHeader(header); err != nil {
		return fmt.Errorf("write tar header: %w", err)
	}

	f, err := os.Open(p)
	if err != nil {
		return fmt.Errorf("open %q: %w", p, err)
	}
	defer f.Close()

	if _, err = io.Copy(tw, f); err != nil {
		return fmt.Errorf("copy %q: %w", p, err)
	}

	return nil
}

// budgetedCopy copies src into dst while drawing from a shared byte budget, so the combined size of
// all entries is bounded and many small entries can't add up to a bomb.
func budgetedCopy(dst io.Writer, src io.Reader, budget *int64) error {
	if *budget < 0 {
		return errSizeLimit
	}

	n, err := io.Copy(dst, io.LimitReader(src, *budget+1))
	*budget -= n

	if err != nil {
		return fmt.Errorf("copy file: %w", err)
	}

	if *budget < 0 {
		return errSizeLimit
	}

	return nil
}

// decompressor wraps src in the decoder for format; the returned func releases it.
func decompressor(src io.Reader, format string) (io.Reader, func(), error) {
	switch format {
	case formatZSTD:
		decoder, err := zstd.NewReader(src)
		if err != nil {
			return nil, nil, fmt.Errorf("create zstd decoder: %w", err)
		}

		return decoder, decoder.Close, nil
	case formatGZIP:
		reader, err := gzip.NewReader(src)
		if err != nil {
			return nil, nil, fmt.Errorf("create gzip reader: %w", err)
		}

		return reader, func() { _ = reader.Close() }, nil
	case formatBZIP2:
		return bzip2.NewReader(src), func() {}, nil
	case formatXZ:
		reader, err := xz.NewReader(src)
		if err != nil {
			return nil, nil, fmt.Errorf("create xz reader: %w", err)
		}

		return reader, func() {}, nil
	default:
		return nil, nil, fmt.Errorf("unsupported compression format: %s", format)
	}
}

// detectFormat names the archive format of data from its leading bytes, or returns "" for anything
// else (including tar, which has no magic).
func detectFormat(data []byte) string {
	for _, format := range formats {
		if bytes.HasPrefix(data, format.magic) {
			return format.name
		}
	}

	return ""
}

// extractAt extracts the archive into destDir, then lifts a lone top-level folder's contents.
func extractAt(r io.ReaderAt, size int64, destDir string) error {
	if err := os.MkdirAll(destDir, DirMode); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	root, err := os.OpenRoot(destDir)
	if err != nil {
		return fmt.Errorf("open destination directory: %w", err)
	}
	defer root.Close()

	x := &extractor{root: root, budget: maxDecompressedSize}

	if err = x.extract(r, size, 0); err != nil {
		return err
	}

	if x.files == 0 {
		return errEmptyArchive
	}

	return liftDirectory(destDir)
}

// extractOrSave extracts the archive, or saves it whole when it is no known archive or is an RB3 package.
func extractOrSave(r io.ReaderAt, size int64, destDir string, name string) error {
	if size < headerSize {
		return fmt.Errorf("download too small to be a song package (%d bytes)", size)
	}

	head := make([]byte, headerSize)
	if _, err := r.ReadAt(head, 0); err != nil {
		return fmt.Errorf("read archive header: %w", err)
	}

	if format := detectFormat(head); format != formatRB3 {
		if extracted, err := extractStaged(r, size, format, destDir); extracted || err != nil {
			return err
		}
	}

	return saveRaw(io.NewSectionReader(r, 0, size), destDir, name)
}

// extractStaged extracts an archive of the given format into a folder inside destDir and only then
// moves the result up, so a failed extraction (corrupt entry, size limit) leaves nothing behind. It
// reports whether it extracted; only data in no known format counts as not extractable, so other
// failures surface.
func extractStaged(r io.ReaderAt, size int64, format string, destDir string) (bool, error) {
	if err := os.MkdirAll(destDir, DirMode); err != nil {
		return false, fmt.Errorf("create destination directory: %w", err)
	}

	staging, err := os.MkdirTemp(destDir, ".cmm-extract-*")
	if err != nil {
		return false, fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	if err = extractAt(r, size, staging); err != nil {
		if format == "" && (errors.Is(err, errUnknownFormat) || errors.Is(err, errEmptyArchive)) {
			return false, nil
		}

		return false, err
	}

	if err = moveEntries(staging, destDir); err != nil {
		return false, err
	}

	return true, nil
}

// liftDirectory moves the contents of a lone top-level folder up into destDir, since many packs wrap
// the song in a folder named after it. macOS zip junk doesn't count and is dropped.
func liftDirectory(destDir string) error {
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return fmt.Errorf("read directory: %w", err)
	}

	var junk []string
	var valid []os.DirEntry

	for _, entry := range entries {
		if name := entry.Name(); name == "__MACOSX" || name == ".DS_Store" || strings.HasPrefix(name, "._") {
			junk = append(junk, name)

			continue
		}

		valid = append(valid, entry)
	}

	if len(valid) != 1 || !valid[0].IsDir() {
		return nil
	}

	// Step the folder aside first: it may contain an entry with its own name (Song/Song/notes.chart).
	staged := filepath.Join(destDir, liftStagingName)
	if err = os.Rename(filepath.Join(destDir, valid[0].Name()), staged); err != nil {
		return fmt.Errorf("stage folder: %w", err)
	}

	if err = moveEntries(staged, destDir); err != nil {
		return err
	}

	for _, name := range junk {
		if err = os.RemoveAll(filepath.Join(destDir, name)); err != nil {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}

	if err = os.Remove(staged); err != nil {
		return fmt.Errorf("remove staged folder: %w", err)
	}

	return nil
}

// localName normalizes an archive entry name to a path under the destination, rejecting anything
// that climbs out of it or names a reserved device.
func localName(name string) (string, bool) {
	name = strings.ToValidUTF8(name, "_")
	cleaned := path.Clean(strings.TrimLeft(strings.ReplaceAll(name, "\\", "/"), "/"))
	local := filepath.FromSlash(cleaned)

	return local, cleaned != "." && filepath.IsLocal(local)
}

// moveEntries renames each entry of from into to, which must be on the same filesystem.
func moveEntries(from string, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return fmt.Errorf("read directory: %w", err)
	}

	for _, entry := range entries {
		if err = os.Rename(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
			return fmt.Errorf("move file: %w", err)
		}
	}

	return nil
}

// saveRaw writes src into destDir as a safe version of name, or name.bin when a folder already has
// that name. The name comes from remote metadata or headers, so it must not be able to shape the path.
func saveRaw(src io.Reader, destDir string, name string) error {
	if err := os.MkdirAll(destDir, DirMode); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	filePath := filepath.Join(destDir, cmp.Or(SafeName(name), "download"))
	if info, err := os.Stat(filePath); err == nil && info.IsDir() {
		filePath += ".bin"
	}

	return WriteFile(filePath, src)
}

// withFile opens the archive at path for fn.
func withFile(path string, fn func(r io.ReaderAt, size int64) error) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat archive: %w", err)
	}

	return fn(file, info.Size())
}
