package audio

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// mp3WindowSize is how much is read to find the first frame and its VBR header.
const mp3WindowSize = 32768

// mp3BitrateTable maps MPEG-1 (true) or 2/2.5 and layer (1-3) to kbps by bitrate index.
var mp3BitrateTable = map[bool]map[int][]int{
	// MPEG Version 1.
	true: {
		1: {0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448}, // Layer I.
		2: {0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384},    // Layer II.
		3: {0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320},     // Layer III.
	},
	// MPEG Version 2 & 2.5.
	false: {
		1: {0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256}, // Layer I.
		2: {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},      // Layer II.
		3: {0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160},      // Layer III.
	},
}

// mp3SampleRateTable maps the frame header's version bits to Hz by sample rate index.
var mp3SampleRateTable = map[int][]int{
	3: {44100, 48000, 32000}, // MPEG1.
	2: {22050, 24000, 16000}, // MPEG2.
	0: {11025, 12000, 8000},  // MPEG2.5.
}

// mp3Frame is a decoded MPEG audio frame header.
type mp3Frame struct {
	bitrate     int // kbps.
	channelMode byte
	length      int // Bytes, header included.
	mpeg1       bool
	sampleRate  int
	samples     int // Per frame.
}

// probeMP3 parses the first audio frame, honouring a Xing/Info or VBRI header when present and otherwise
// counting the frames.
func probeMP3(f *os.File, size int64) (*Info, error) {
	// An ID3v2 tag (10-byte header + synchsafe size) often carries cover art and can be any size, so
	// it is skipped with a seek rather than read into the frame window.
	var audioStart int64

	var id3 [10]byte
	if _, err := io.ReadFull(f, id3[:]); err == nil && string(id3[0:3]) == "ID3" {
		audioStart = 10 + (int64(id3[6]&0x7f)<<21 | int64(id3[7]&0x7f)<<14 | int64(id3[8]&0x7f)<<7 | int64(id3[9]&0x7f))
	}

	if audioStart >= size {
		return nil, errors.New("no mp3 frame sync found")
	}

	if _, err := f.Seek(audioStart, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek mp3 audio: %w", err)
	}

	// Enough for the first frame's VBR header plus some leading junk.
	buf := make([]byte, min(size-audioStart, mp3WindowSize))
	if _, err := io.ReadFull(f, buf); err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("read mp3 frames: %w", err)
	}

	frameOff, first := findMP3Frame(buf)
	if frameOff < 0 {
		return nil, errors.New("no mp3 frame sync found")
	}

	if xing := parseXing(buf, frameOff, mp3SideInfoSize(first.mpeg1, first.channelMode), first.samples, first.sampleRate); xing != nil {
		return xing, nil
	}

	if vbri := parseVBRI(buf, frameOff, first.samples, first.sampleRate); vbri != nil {
		return vbri, nil
	}

	// With no VBR header to say how long the file is, every frame is counted: a VBR file's start (often
	// a quiet intro) says little about its average bitrate.
	frames, audioBytes := countMP3Frames(f, audioStart+int64(frameOff), size)
	durationMS := int(int64(frames) * int64(first.samples) * 1000 / int64(first.sampleRate))

	return &Info{Codec: "mp3", BitrateKBPS: bitsToKBPS(audioBytes, durationMS), DurationMS: durationMS}, nil
}

// parseMP3Frame decodes the frame header in h (4 bytes), reporting false for anything that isn't one.
func parseMP3Frame(h []byte) (mp3Frame, bool) {
	if h[0] != 0xFF || h[1]&0xE0 != 0xE0 {
		return mp3Frame{}, false
	}

	versionBits := (h[1] >> 3) & 0x03 // 00=2.5, 10=2, 11=1.
	layerBits := (h[1] >> 1) & 0x03   // 01=III, 10=II, 11=I.
	bitrateIdx := int(h[2]>>4) & 0x0F
	sampleIdx := int(h[2]>>2) & 0x03
	padding := int(h[2]>>1) & 0x01

	layer := [...]int{0, 3, 2, 1}[layerBits]
	sampleRates, ok := mp3SampleRateTable[int(versionBits)]

	if !ok || layer == 0 || bitrateIdx == 0 || bitrateIdx == 15 || sampleIdx == 3 {
		return mp3Frame{}, false
	}

	frame := mp3Frame{mpeg1: versionBits == 0x03, channelMode: (h[3] >> 6) & 0x03, sampleRate: sampleRates[sampleIdx]}
	frame.bitrate = mp3BitrateTable[frame.mpeg1][layer][bitrateIdx]

	switch {
	case layer == 1:
		frame.samples = 384
		frame.length = (12*frame.bitrate*1000/frame.sampleRate + padding) * 4
	case layer == 3 && !frame.mpeg1:
		frame.samples = 576
	default:
		frame.samples = 1152
	}

	if layer != 1 {
		frame.length = frame.samples/8*frame.bitrate*1000/frame.sampleRate + padding
	}

	return frame, true
}

// findMP3Frame returns the offset and header of the first frame in buf, or -1. Leading junk can hold
// a sync pattern too, so a header only counts when another frame follows it (or buf ends first).
func findMP3Frame(buf []byte) (int, mp3Frame) {
	for i := 0; i+4 <= len(buf); i++ {
		frame, ok := parseMP3Frame(buf[i : i+4])
		if !ok {
			continue
		}

		if next := i + frame.length; next+4 > len(buf) {
			return i, frame
		} else if _, ok = parseMP3Frame(buf[next : next+4]); ok {
			return i, frame
		}
	}

	return -1, mp3Frame{}
}

// countMP3Frames hops header to header from off, returning how many frames there are and the bytes
// they span. It stops at the first non-frame, such as a trailing ID3v1 tag.
func countMP3Frames(r io.ReaderAt, off int64, size int64) (int, int64) {
	br := bufio.NewReader(io.NewSectionReader(r, off, size-off))
	frames := 0

	var audioBytes int64

	for {
		header, err := br.Peek(4)
		if err != nil {
			break
		}

		frame, ok := parseMP3Frame(header)
		if !ok || frame.length <= 0 {
			break
		}

		frames++
		audioBytes += int64(frame.length)

		if _, err = br.Discard(frame.length); err != nil {
			break
		}
	}

	return frames, min(audioBytes, size-off)
}

// mp3SideInfoSize returns the side-information size for the given version/channel mode.
func mp3SideInfoSize(mpeg1 bool, channelMode byte) int {
	mono := channelMode == 0x03

	if mpeg1 {
		if mono {
			return 17
		}

		return 32
	}

	if mono {
		return 9
	}

	return 17
}

// parseXing reads a Xing/Info VBR header, returning nil if none is present.
func parseXing(buf []byte, frameOff int, sideInfoSize int, samplesPerFrame int, sampleRate int) *Info {
	tagOff := frameOff + 4 + sideInfoSize
	if tagOff+8 > len(buf) {
		return nil
	}

	tag := string(buf[tagOff : tagOff+4])
	if tag != "Xing" && tag != "Info" {
		return nil
	}

	flags := binary.BigEndian.Uint32(buf[tagOff+4 : tagOff+8])
	pos := tagOff + 8

	var frames, size uint32

	if flags&0x0001 != 0 { // Frames field present.
		if pos+4 > len(buf) {
			return nil
		}

		frames = binary.BigEndian.Uint32(buf[pos : pos+4])
		pos += 4
	}

	if flags&0x0002 != 0 { // Bytes field present.
		if pos+4 > len(buf) {
			return nil
		}

		size = binary.BigEndian.Uint32(buf[pos : pos+4])
	}

	return vbrInfo(frames, size, samplesPerFrame, sampleRate)
}

// parseVBRI reads a Fraunhofer VBRI header, which sits 32 bytes after the first frame's header,
// returning nil if none is present.
func parseVBRI(buf []byte, frameOff int, samplesPerFrame int, sampleRate int) *Info {
	tagOff := frameOff + 4 + 32
	if tagOff+18 > len(buf) || string(buf[tagOff:tagOff+4]) != "VBRI" {
		return nil
	}

	// Version, delay and quality (2 bytes each) come before the byte and frame counts.
	size := binary.BigEndian.Uint32(buf[tagOff+10 : tagOff+14])
	frames := binary.BigEndian.Uint32(buf[tagOff+14 : tagOff+18])

	return vbrInfo(frames, size, samplesPerFrame, sampleRate)
}

// vbrInfo derives duration and average bitrate from a VBR header's frame and byte counts, or nil
// without both, so the caller counts the frames instead.
func vbrInfo(frames uint32, size uint32, samplesPerFrame int, sampleRate int) *Info {
	if frames == 0 || size == 0 || sampleRate == 0 {
		return nil
	}

	durationMS := int((int64(frames) * int64(samplesPerFrame) * 1000) / int64(sampleRate))

	return &Info{Codec: "mp3", BitrateKBPS: bitsToKBPS(int64(size), durationMS), DurationMS: durationMS}
}
