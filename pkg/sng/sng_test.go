package sng

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"io"
	"reflect"
	"testing"
)

// header returns the fixed SNGPKG preamble (magic + version + 16-byte zero XOR mask).
func header() []byte {
	b := []byte("SNGPKG")
	b = binary.LittleEndian.AppendUint32(b, 1)
	return append(b, make([]byte, 16)...)
}

// buildValidSNG assembles a single-file SNG body to spec. The XOR mask is all zeros, so masking is
// simply data[i] ^ byte(i). The contents index is the absolute offset of the file data.
func buildValidSNG(name string, data []byte, meta map[string]string) []byte {
	le := binary.LittleEndian

	var entries []byte
	for k, v := range meta {
		entries = le.AppendUint32(entries, uint32(len(k)))
		entries = append(entries, k...)
		entries = le.AppendUint32(entries, uint32(len(v)))
		entries = append(entries, v...)
	}

	metaSection := le.AppendUint64(nil, uint64(len(meta)))
	metaSection = append(metaSection, entries...)

	fileIndex := le.AppendUint64(nil, 1) // File count.
	fileIndex = append(fileIndex, byte(len(name)))
	fileIndex = append(fileIndex, name...)
	fileIndex = le.AppendUint64(fileIndex, uint64(len(data))) // Contents length.

	body := header()
	body = le.AppendUint64(body, uint64(len(metaSection))) // Metadata section length.
	body = append(body, metaSection...)
	body = le.AppendUint64(body, uint64(len(fileIndex)+8)) // File index section length (unused by Decode).
	body = append(body, fileIndex...)

	// The data begins after the contents-index field (8) and the file-data-length field (8).
	contentsIndex := len(body) + 8 + 8
	body = le.AppendUint64(body, uint64(contentsIndex))
	body = le.AppendUint64(body, uint64(len(data))) // File data section length.

	masked := make([]byte, len(data))
	for i := range data {
		masked[i] = data[i] ^ byte(i&0xFF)
	}

	return append(body, masked...)
}

func TestDecode(t *testing.T) {
	le := binary.LittleEndian

	negativeKeyLen := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0)                     // Metadata section length.
		b = le.AppendUint64(b, 1)                     // Metadata count.
		return le.AppendUint32(b, uint32(0xFFFFFFFF)) // Key length -1 as int32.
	}

	hugeMetadataCount := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0)        // Metadata section length.
		return le.AppendUint64(b, 1<<50) // Metadata count far beyond remaining bytes.
	}

	hugeFileCount := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0)        // Metadata section length.
		b = le.AppendUint64(b, 0)        // Metadata count.
		b = le.AppendUint64(b, 0)        // File index section length.
		return le.AppendUint64(b, 1<<50) // File count far beyond remaining bytes.
	}

	overflowContentsIndex := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0)     // Metadata section length.
		b = le.AppendUint64(b, 0)     // Metadata count.
		b = le.AppendUint64(b, 0)     // File index section length.
		b = le.AppendUint64(b, 1)     // File count.
		b = append(b, 1)              // Filename length.
		b = append(b, 'a')            // Filename.
		b = le.AppendUint64(b, 10)    // Contents length.
		b = le.AppendUint64(b, 1<<63) // Contents index -> negative int64.
		return le.AppendUint64(b, 0)  // File data section length.
	}

	// Two entries naming the same 4 bytes, so decoding would copy them out twice.
	overlappingEntries := func(dataLen uint64) []byte {
		b := header()
		b = le.AppendUint64(b, 0) // Metadata section length.
		b = le.AppendUint64(b, 0) // Metadata count.
		b = le.AppendUint64(b, 0) // File index section length.
		b = le.AppendUint64(b, 2) // File count.
		dataStart := len(b) + 2*(1+1+8+8) + 8

		for _, name := range []byte("ab") {
			b = append(b, 1, name)
			b = le.AppendUint64(b, 4)
			b = le.AppendUint64(b, uint64(dataStart))
		}

		b = le.AppendUint64(b, dataLen) // File data section length.

		return append(b, 0, 0, 0, 0)
	}

	// The index section claims one entry's worth of bytes, but the count asks for three.
	countBeyondIndexLength := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0)  // Metadata section length.
		b = le.AppendUint64(b, 0)  // Metadata count.
		b = le.AppendUint64(b, 17) // File index section length.
		b = le.AppendUint64(b, 3)  // File count.

		return append(b, make([]byte, 100)...)
	}

	// Each metadata entry takes at least 8 bytes, so 12 bytes can't hold 2.
	metadataCountBeyondData := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0) // Metadata section length.
		b = le.AppendUint64(b, 2) // Metadata count.

		return append(b, make([]byte, 12)...)
	}

	// The archive claims to be huge, so only maxSectionSize turns the count away; make() would panic.
	countBeyondSectionCap := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0)     // Metadata section length.
		b = le.AppendUint64(b, 0)     // Metadata count.
		b = le.AppendUint64(b, 1<<60) // File index section length.
		b = le.AppendUint64(b, 1<<50) // File count.

		return b
	}

	// Each value fits the per-string cap, but together they pass maxSectionSize.
	metadataBeyondSectionCap := func() []byte {
		b := header()
		b = le.AppendUint64(b, 0) // Metadata section length.
		b = le.AppendUint64(b, 2) // Metadata count.

		for _, key := range []byte("ab") {
			b = le.AppendUint32(b, 1)
			b = append(b, key)
			b = le.AppendUint32(b, 9<<20)
			b = append(b, make([]byte, 9<<20)...)
		}

		// An empty index and data section, so only the metadata cap can fail it.
		b = le.AppendUint64(b, 0)
		b = le.AppendUint64(b, 0)

		return le.AppendUint64(b, 0)
	}

	longData := bytes.Repeat([]byte("0123456789abcdef"), 40)

	tests := []struct {
		name     string
		body     []byte
		size     int64
		wantOK   bool
		wantMeta map[string]string
		wantData string
	}{
		{
			// Built to spec (the contents index is an absolute offset from the start of the body), as
			// Decode consumes real .sng files from Chorus.
			name:     "valid",
			body:     buildValidSNG("notes.chart", []byte("[Song]\n"), map[string]string{"name": "Test Song"}),
			wantOK:   true,
			wantMeta: map[string]string{"name": "Test Song"},
			wantData: "[Song]\n",
		},
		// Longer than 256 bytes so the position byte of the mask wraps.
		{
			name:     "valid long file",
			body:     buildValidSNG("notes.chart", longData, nil),
			wantOK:   true,
			wantMeta: map[string]string{},
			wantData: string(longData),
		},
		// Attacker-controlled length, count and index fields must be rejected with an error rather than
		// a panic (makeslice, huge allocation, or negative slice index): these bodies arrive from
		// untrusted download sources.
		{name: "negative key length", body: negativeKeyLen()},
		{name: "huge metadata count", body: hugeMetadataCount()},
		{name: "huge file count", body: hugeFileCount()},
		{name: "file count beyond the index length", body: countBeyondIndexLength()},
		{name: "metadata count beyond the data", body: metadataCountBeyondData()},
		{name: "metadata beyond the section cap", body: metadataBeyondSectionCap()},
		{name: "file count beyond the section cap", body: countBeyondSectionCap(), size: 1 << 60},
		{name: "overflowing contents index", body: overflowContentsIndex()},
		{name: "overlapping entries", body: overlappingEntries(4)},
		// A length that wraps negative as int64 would otherwise lift the overlap cap.
		{name: "overlapping entries with wrapping data length", body: overlappingEntries(1 << 63)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Decode() panicked on %s: %v", tt.name, r)
				}
			}()

			decoded, err := Decode(bytes.NewReader(tt.body), cmp.Or(tt.size, int64(len(tt.body))))
			if !tt.wantOK {
				if err == nil {
					t.Errorf("Decode() expected error for %s, got nil", tt.name)
				}

				return
			}

			if err != nil {
				t.Fatalf("Decode() error = %v", err)
			}

			if !reflect.DeepEqual(decoded.Metadata, tt.wantMeta) {
				t.Errorf("Decode() metadata = %#v, want %#v", decoded.Metadata, tt.wantMeta)
			}

			if len(decoded.Files) != 1 {
				t.Fatalf("Decode() returned %d files, want 1", len(decoded.Files))
			}

			got, err := io.ReadAll(decoded.Files[0].Open())
			if err != nil {
				t.Fatalf("read file: %v", err)
			}

			if string(got) != tt.wantData {
				t.Errorf("file = %q, want %q", got, tt.wantData)
			}
		})
	}
}

func TestSNGINI(t *testing.T) {
	t.Run("keeps keys on one line", func(t *testing.T) {
		got := string((&SNG{Metadata: map[string]string{"x = 1\n[Song]\nname": "v"}}).INI())

		if want := "[Song]\nx = 1[Song]name = v\n"; got != want {
			t.Errorf("INI() = %q, want %q", got, want)
		}
	})
}
