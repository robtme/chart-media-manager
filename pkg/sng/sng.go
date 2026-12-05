// Package sng decodes SNG (SoNG Package) files, the single-file chart container Clone Hero and
// Chorus use.
//
// A file is a header with an XOR mask, a metadata section of song.ini key-value pairs, a file index,
// and the file data, masked with that XOR key (obfuscation, not encryption). Length and offset fields
// are validated against the remaining bytes before anything is allocated, since files come from the
// network.
//
// Specification: https://github.com/mdsitton/SngFileFormat.
package sng

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

const (
	// maxSectionSize caps the metadata and file index, which a decompression bomb can otherwise back
	// with real bytes.
	maxSectionSize = 16 << 20 // 16 MiB.
	// minIndexEntrySize is a file index entry with an empty name: its name length, contents length and offset.
	minIndexEntrySize = 1 + 8 + 8
	// minMetadataEntrySize is a metadata entry with an empty key and value: their two 4-byte lengths.
	minMetadataEntrySize = 4 + 4
)

// File represents a file in an SNG archive.
type File struct {
	data *io.SectionReader
	mask []byte
	Name string
}

// Open returns a reader over the unmasked contents. Each call starts at the beginning.
func (f *File) Open() io.Reader {
	return &unmasker{mask: f.mask, src: io.NewSectionReader(f.data, 0, f.data.Size())}
}

// unmasker undoes the XOR mask as bytes are read; the mask is keyed by position in the file.
type unmasker struct {
	mask []byte
	pos  int64
	src  io.Reader
}

func (u *unmasker) Read(p []byte) (int, error) {
	n, err := u.src.Read(p)
	for i := range n {
		p[i] ^= u.mask[u.pos%16] ^ byte(u.pos&0xFF)
		u.pos++
	}

	return n, err //nolint:wrapcheck // io.EOF must pass through unwrapped.
}

// SNG represents a decoded SNG archive.
type SNG struct {
	Files    []File
	Metadata map[string]string
}

// INI renders the metadata as a song.ini. Keys are sorted so the output is stable, and line breaks are
// dropped from keys and values so neither can inject extra keys or sections.
func (s *SNG) INI() []byte {
	var ini strings.Builder

	ini.WriteString("[Song]\n")

	oneLine := strings.NewReplacer("\r", "", "\n", "")

	for _, key := range slices.Sorted(maps.Keys(s.Metadata)) {
		_, _ = fmt.Fprintf(&ini, "%s = %s\n", oneLine.Replace(key), oneLine.Replace(s.Metadata[key]))
	}

	return []byte(ini.String())
}

// Decode reads an SNG file's header, metadata and file index from r, which is size bytes long, and
// returns the decoded contents. File data stays in r until a File is opened.
func Decode(r io.ReaderAt, size int64) (*SNG, error) {
	sr := io.NewSectionReader(r, 0, size)

	xorMask, err := readHeader(sr)
	if err != nil {
		return nil, err
	}

	metadata, err := readMetadata(sr)
	if err != nil {
		return nil, err
	}

	index, err := readIndex(sr)
	if err != nil {
		return nil, err
	}

	files, err := readFiles(sr, index, xorMask)
	if err != nil {
		return nil, err
	}

	return &SNG{Metadata: metadata, Files: files}, nil
}

// fileEntry is one file index entry: where a file's masked bytes sit in the archive.
type fileEntry struct {
	length uint64
	name   string
	offset uint64
}

// readFiles wraps each indexed file's masked bytes in a File. Offsets are absolute, and every one is
// checked against the archive size. Entries may overlap, so their lengths together are capped at the data
// section's, or a small file could have the same bytes read out once per entry.
func readFiles(r *io.SectionReader, index []fileEntry, xorMask []byte) ([]File, error) {
	var fileDataLen uint64
	if err := binary.Read(r, binary.LittleEndian, &fileDataLen); err != nil {
		return nil, fmt.Errorf("read file data length: %w", err)
	}

	fileDataStart, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, fmt.Errorf("get file data start: %w", err)
	}

	size := uint64(r.Size())

	// Unsigned and in subtraction form, as below, so a huge length can't wrap past the check.
	if uint64(fileDataStart) > size || fileDataLen > size-uint64(fileDataStart) {
		return nil, fmt.Errorf("file data section extends beyond file: start=%d, len=%d, total=%d",
			fileDataStart, fileDataLen, size)
	}

	files := make([]File, 0, len(index))

	var total uint64

	for _, entry := range index {
		// Checked as unsigned, in subtraction form, so neither a huge offset nor offset+length can
		// overflow past the bound.
		if entry.offset > size || entry.length > size-entry.offset {
			return nil, fmt.Errorf("file %s extends beyond data: start=%d, len=%d, total=%d",
				entry.name, entry.offset, entry.length, size)
		}

		if total += entry.length; total > fileDataLen {
			return nil, fmt.Errorf("files total more than the %d-byte data section", fileDataLen)
		}

		files = append(files, File{
			data: io.NewSectionReader(r, int64(entry.offset), int64(entry.length)),
			mask: xorMask,
			Name: entry.name,
		})
	}

	return files, nil
}

// remaining is how many bytes r has left to read.
func remaining(r *io.SectionReader) uint64 {
	pos, _ := r.Seek(0, io.SeekCurrent) // Seeking a SectionReader to its current offset can't fail.

	return uint64(r.Size() - pos)
}

// readHeader checks the SNGPKG identifier and returns the XOR mask the file data is masked with.
func readHeader(r *io.SectionReader) ([]byte, error) {
	header := make([]byte, 6)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}

	if !bytes.Equal(header, []byte("SNGPKG")) {
		return nil, fmt.Errorf("invalid SNG header: expected SNGPKG, got %s", string(header))
	}

	var version uint32
	if err := binary.Read(r, binary.LittleEndian, &version); err != nil {
		return nil, fmt.Errorf("read version: %w", err)
	}

	xorMask := make([]byte, 16)
	if _, err := io.ReadFull(r, xorMask); err != nil {
		return nil, fmt.Errorf("read xor mask: %w", err)
	}

	return xorMask, nil
}

// readIndex reads the file index. Each entry takes at least 17 bytes, so a count above that share of
// the index length, the remaining bytes or maxSectionSize is malformed; names together are capped too.
func readIndex(r *io.SectionReader) ([]fileEntry, error) {
	var indexLen uint64
	if err := binary.Read(r, binary.LittleEndian, &indexLen); err != nil {
		return nil, fmt.Errorf("read file index length: %w", err)
	}

	var count uint64
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, fmt.Errorf("read file count: %w", err)
	}

	if count > min(indexLen, remaining(r), maxSectionSize)/minIndexEntrySize {
		return nil, fmt.Errorf("file count %d exceeds remaining data %d", count, remaining(r))
	}

	index := make([]fileEntry, count)

	var total uint64

	for i := range count {
		var nameLen byte
		if err := binary.Read(r, binary.LittleEndian, &nameLen); err != nil {
			return nil, fmt.Errorf("read filename length for file %d: %w", i, err)
		}

		if total += uint64(nameLen); total > maxSectionSize {
			return nil, fmt.Errorf("file names total more than %d bytes", maxSectionSize)
		}

		name := make([]byte, nameLen)
		if _, err := io.ReadFull(r, name); err != nil {
			return nil, fmt.Errorf("read filename for file %d: %w", i, err)
		}

		index[i].name = string(name)

		if err := binary.Read(r, binary.LittleEndian, &index[i].length); err != nil {
			return nil, fmt.Errorf("read contents length for file %d (%s): %w", i, index[i].name, err)
		}

		if err := binary.Read(r, binary.LittleEndian, &index[i].offset); err != nil {
			return nil, fmt.Errorf("read contents index for file %d (%s): %w", i, index[i].name, err)
		}
	}

	return index, nil
}

// readLenPrefixed reads a 4-byte little-endian length followed by that many bytes. The length is
// signed in the SNG format; a negative value (or one past the remaining bytes or maxSectionSize) is
// rejected before allocating so a malformed file cannot panic makeslice or force a huge allocation.
func readLenPrefixed(r *io.SectionReader, what string) ([]byte, error) {
	var length int32
	if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
		return nil, fmt.Errorf("read %s length: %w", what, err)
	}

	if length < 0 || uint64(length) > min(remaining(r), maxSectionSize) {
		return nil, fmt.Errorf("invalid %s length %d (remaining %d)", what, length, remaining(r))
	}

	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}

	return buf, nil
}

// readMetadata reads the song.ini key-value section. Each entry takes at least 8 bytes, so a count
// above that share of the remaining bytes is malformed, and the section is capped at maxSectionSize.
func readMetadata(r *io.SectionReader) (map[string]string, error) {
	var metadataLen uint64
	if err := binary.Read(r, binary.LittleEndian, &metadataLen); err != nil {
		return nil, fmt.Errorf("read metadata length: %w", err)
	}

	var count uint64
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, fmt.Errorf("read metadata count: %w", err)
	}

	if count > remaining(r)/minMetadataEntrySize {
		return nil, fmt.Errorf("metadata count %d exceeds remaining data %d", count, remaining(r))
	}

	metadata := make(map[string]string)

	var total uint64

	for range count {
		key, err := readLenPrefixed(r, "metadata key")
		if err != nil {
			return nil, err
		}

		value, err := readLenPrefixed(r, "metadata value")
		if err != nil {
			return nil, err
		}

		// Counting each entry's length prefixes also stops a flood of empty entries.
		if total += minMetadataEntrySize + uint64(len(key)+len(value)); total > maxSectionSize {
			return nil, fmt.Errorf("metadata totals more than %d bytes", maxSectionSize)
		}

		metadata[string(key)] = string(value)
	}

	return metadata, nil
}
