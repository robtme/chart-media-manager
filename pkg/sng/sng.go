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
	// minIndexEntrySize is a file index entry with an empty name: its name length, contents length and offset.
	minIndexEntrySize = 1 + 8 + 8
	// minMetadataEntrySize is a metadata entry with an empty key and value: their two 4-byte lengths.
	minMetadataEntrySize = 4 + 4
)

// File represents a file in an SNG archive.
type File struct {
	Name string
	Data []byte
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

// Decode extracts an SNG file and returns the decoded contents.
func Decode(body []byte) (*SNG, error) {
	r := bytes.NewReader(body)

	xorMask, err := readHeader(r)
	if err != nil {
		return nil, err
	}

	metadata, err := readMetadata(r)
	if err != nil {
		return nil, err
	}

	index, err := readIndex(r)
	if err != nil {
		return nil, err
	}

	files, err := readFiles(r, body, index, xorMask)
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

// readFiles unmasks each indexed file from body. Offsets are absolute, and every one is checked
// against body before it's sliced. Entries may overlap, so their lengths together are capped at the data
// section's, or a small file could have the same bytes copied out once per entry.
func readFiles(r *bytes.Reader, body []byte, index []fileEntry, xorMask []byte) ([]File, error) {
	var fileDataLen uint64
	if err := binary.Read(r, binary.LittleEndian, &fileDataLen); err != nil {
		return nil, fmt.Errorf("read file data length: %w", err)
	}

	fileDataStart, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, fmt.Errorf("get file data start: %w", err)
	}

	// Unsigned and in subtraction form, as below, so a huge length can't wrap past the check.
	if uint64(fileDataStart) > uint64(len(body)) || fileDataLen > uint64(len(body))-uint64(fileDataStart) {
		return nil, fmt.Errorf("file data section extends beyond file: start=%d, len=%d, total=%d",
			fileDataStart, fileDataLen, len(body))
	}

	files := make([]File, 0, len(index))
	bodyLen := uint64(len(body))

	var total uint64

	for _, entry := range index {
		// Checked as unsigned, in subtraction form, so neither a huge offset nor offset+length can
		// overflow past the bound.
		if entry.offset > bodyLen || entry.length > bodyLen-entry.offset {
			return nil, fmt.Errorf("file %s extends beyond data: start=%d, len=%d, total=%d",
				entry.name, entry.offset, entry.length, len(body))
		}

		if total += entry.length; total > fileDataLen {
			return nil, fmt.Errorf("files total more than the %d-byte data section", fileDataLen)
		}

		masked := body[entry.offset : entry.offset+entry.length]
		data := make([]byte, entry.length)

		for i := range entry.length {
			data[i] = masked[i] ^ xorMask[i%16] ^ byte(i&0xFF)
		}

		files = append(files, File{Name: entry.name, Data: data})
	}

	return files, nil
}

// readHeader checks the SNGPKG identifier and returns the XOR mask the file data is masked with.
func readHeader(r *bytes.Reader) ([]byte, error) {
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
// the index section's length or of the remaining bytes is malformed, which also stops a hostile count
// forcing a giant make().
func readIndex(r *bytes.Reader) ([]fileEntry, error) {
	var indexLen uint64
	if err := binary.Read(r, binary.LittleEndian, &indexLen); err != nil {
		return nil, fmt.Errorf("read file index length: %w", err)
	}

	var count uint64
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, fmt.Errorf("read file count: %w", err)
	}

	if count > min(indexLen, uint64(r.Len()))/minIndexEntrySize {
		return nil, fmt.Errorf("file count %d exceeds remaining data %d", count, r.Len())
	}

	index := make([]fileEntry, count)

	for i := range count {
		var nameLen byte
		if err := binary.Read(r, binary.LittleEndian, &nameLen); err != nil {
			return nil, fmt.Errorf("read filename length for file %d: %w", i, err)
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
// signed in the SNG format; a negative value (or one larger than the reader's remaining bytes) is
// rejected before allocating so a malformed file cannot panic makeslice or force a huge allocation.
func readLenPrefixed(r *bytes.Reader, what string) ([]byte, error) {
	var length int32
	if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
		return nil, fmt.Errorf("read %s length: %w", what, err)
	}

	if length < 0 || int64(length) > int64(r.Len()) {
		return nil, fmt.Errorf("invalid %s length %d (remaining %d)", what, length, r.Len())
	}

	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}

	return buf, nil
}

// readMetadata reads the song.ini key-value section. Each entry takes at least 8 bytes, so a count
// above that share of the remaining bytes is malformed.
func readMetadata(r *bytes.Reader) (map[string]string, error) {
	var metadataLen uint64
	if err := binary.Read(r, binary.LittleEndian, &metadataLen); err != nil {
		return nil, fmt.Errorf("read metadata length: %w", err)
	}

	var count uint64
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, fmt.Errorf("read metadata count: %w", err)
	}

	if count > uint64(r.Len())/minMetadataEntrySize {
		return nil, fmt.Errorf("metadata count %d exceeds remaining data %d", count, r.Len())
	}

	metadata := make(map[string]string)

	for range count {
		key, err := readLenPrefixed(r, "metadata key")
		if err != nil {
			return nil, err
		}

		value, err := readLenPrefixed(r, "metadata value")
		if err != nil {
			return nil, err
		}

		metadata[string(key)] = string(value)
	}

	return metadata, nil
}
