package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

// firstOggPageBody returns the body of the Ogg page at the start of buf, truncated to what buf holds.
func firstOggPageBody(buf []byte) ([]byte, error) {
	// Header is 27 bytes before the segment table.
	if len(buf) < 27 {
		return nil, io.ErrUnexpectedEOF
	}

	if string(buf[:4]) != "OggS" {
		return nil, errors.New("missing ogg capture pattern")
	}

	segCount := int(buf[26])

	if 27+segCount > len(buf) {
		return nil, io.ErrUnexpectedEOF
	}

	bodyLen := 0
	for _, seg := range buf[27 : 27+segCount] {
		bodyLen += int(seg)
	}

	bodyStart := 27 + segCount

	return buf[bodyStart:min(bodyStart+bodyLen, len(buf))], nil
}

// probeOgg detects the codec from the first page and computes the bitrate.
func probeOgg(f *os.File, size int64) (*Info, error) {
	// The identification header lives in the first page; 8 KB is plenty.
	head := make([]byte, min(size, 8192))
	if _, err := io.ReadFull(f, head); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("read ogg header: %w", err)
	}

	body, err := firstOggPageBody(head)
	if err != nil {
		return nil, err
	}

	switch {
	case len(body) >= 7 && body[0] == 0x01 && string(body[1:7]) == "vorbis":
		return probeVorbis(f, size, body)
	case len(body) >= 8 && string(body[0:8]) == "OpusHead":
		return probeOpus(f, size, body)
	default:
		return nil, errors.New("unrecognized ogg codec")
	}
}

// probeVorbis parses the Vorbis identification header and prefers its nominal bitrate.
func probeVorbis(f *os.File, size int64, idHeader []byte) (*Info, error) {
	// Layout after the 7-byte "\x01vorbis" packet type:
	//   version(4) channels(1) sample_rate(4) br_max(4) br_nominal(4) br_min(4).
	if len(idHeader) < 7+4+1+4+4+4 {
		return nil, io.ErrUnexpectedEOF
	}

	sampleRate := binary.LittleEndian.Uint32(idHeader[12:16])
	nominal := int32(binary.LittleEndian.Uint32(idHeader[20:24]))

	durationMS, err := oggDurationMS(f, size, int64(sampleRate))
	if err != nil {
		return nil, err
	}

	info := &Info{Codec: "vorbis", DurationMS: durationMS}

	if nominal > 0 {
		info.BitrateKBPS = int(nominal) / 1000
	} else {
		info.BitrateKBPS = bitsToKBPS(size, durationMS)
	}

	return info, nil
}

// probeOpus parses the Opus identification header. Opus carries no nominal
// bitrate, so it is always derived from size and duration.
func probeOpus(f *os.File, size int64, idHeader []byte) (*Info, error) {
	// Layout: "OpusHead"(8) version(1) channels(1) pre_skip(2) input_rate(4) ...
	if len(idHeader) < 12 {
		return nil, io.ErrUnexpectedEOF
	}

	preSkip := int64(binary.LittleEndian.Uint16(idHeader[10:12]))

	// Opus granule positions are always expressed in 48 kHz samples.
	lastGranule, err := lastOggGranule(f, size)
	if err != nil {
		return nil, err
	}

	durationMS := 0
	if lastGranule > preSkip {
		durationMS = int((lastGranule - preSkip) / 48)
	}

	return &Info{
		Codec:       "opus",
		DurationMS:  durationMS,
		BitrateKBPS: bitsToKBPS(size, durationMS),
	}, nil
}

// oggDurationMS computes duration from the final granule position and sample rate.
func oggDurationMS(f *os.File, size int64, sampleRate int64) (int, error) {
	if sampleRate <= 0 {
		return 0, nil
	}

	granule, err := lastOggGranule(f, size)
	if err != nil {
		return 0, err
	}

	// A corrupt granule must not overflow the millisecond conversion into a negative duration.
	if granule <= 0 || granule > math.MaxInt64/1000 {
		return 0, nil
	}

	return int((granule * 1000) / sampleRate), nil
}

// lastOggGranule scans the tail of the file for the final Ogg page and returns
// its granule position (total decoded samples so far).
func lastOggGranule(f *os.File, size int64) (int64, error) {
	const tailSize = 65536

	readSize := min(size, tailSize)
	start := size - readSize

	buf := make([]byte, readSize)
	if _, err := f.ReadAt(buf, start); err != nil && !errors.Is(err, io.EOF) {
		return 0, fmt.Errorf("read ogg tail: %w", err)
	}

	idx := bytes.LastIndex(buf, []byte("OggS"))
	if idx < 0 || idx+14 > len(buf) {
		return 0, nil
	}

	return int64(binary.LittleEndian.Uint64(buf[idx+6 : idx+14])), nil
}
