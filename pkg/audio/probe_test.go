package audio

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// writeTemp writes data to a temp file with the given name and returns its path.
func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}

	return path
}

// buildOggPage assembles a single Ogg page with the given granule and body.
func buildOggPage(granule int64, body []byte) []byte {
	page := make([]byte, 0, 27+1+len(body))
	page = append(page, 'O', 'g', 'g', 'S')
	page = append(page, 0)    // Version.
	page = append(page, 0x02) // Header type (first page).

	gp := make([]byte, 8)
	binary.LittleEndian.PutUint64(gp, uint64(granule))
	page = append(page, gp...)

	page = append(page, 0, 0, 0, 0) // Serial.
	page = append(page, 0, 0, 0, 0) // Page sequence.
	page = append(page, 0, 0, 0, 0) // CRC.

	// Single segment describing the whole body (body must be < 255 bytes).
	page = append(page, 1)
	page = append(page, byte(len(body)))
	page = append(page, body...)

	return page
}

// buildVorbis returns a one-second Ogg Vorbis stream at a nominal 160 kbps.
func buildVorbis() []byte {
	body := make([]byte, 0, 30)
	body = append(body, 0x01)
	body = append(body, []byte("vorbis")...)
	body = append(body, 0, 0, 0, 0) // Version.
	body = append(body, 2)          // Channels.

	sr := make([]byte, 4)
	binary.LittleEndian.PutUint32(sr, 44100)
	body = append(body, sr...)

	body = append(body, 0, 0, 0, 0) // bitrate_max.

	nom := make([]byte, 4)
	binary.LittleEndian.PutUint32(nom, 160000)
	body = append(body, nom...) // bitrate_nominal.

	body = append(body, 0, 0, 0, 0) // bitrate_min.
	body = append(body, 0xB8)       // Blocksize.
	body = append(body, 0x01)       // Framing.

	return buildOggPage(44100, body)
}

// buildOpus returns a one-second Ogg Opus stream.
func buildOpus() []byte {
	body := make([]byte, 0, 19)
	body = append(body, []byte("OpusHead")...)
	body = append(body, 1) // Version.
	body = append(body, 2) // Channels.

	ps := make([]byte, 2)
	binary.LittleEndian.PutUint16(ps, 312)
	body = append(body, ps...) // Pre-skip.

	ir := make([]byte, 4)
	binary.LittleEndian.PutUint32(ir, 48000)
	body = append(body, ir...) // Input sample rate.

	body = append(body, 0, 0) // Output gain.
	body = append(body, 0)    // Mapping family.

	// Granule 48312 - preSkip 312 = 48000 samples @48kHz = 1000ms.
	return buildOggPage(48312, body)
}

// buildMP3 returns one second of 128 kbps CBR MP3 (MPEG1 Layer III, 44100 Hz, stereo) behind an ID3v2
// tag with tagBody bytes of body, or no tag when tagBody is 0.
func buildMP3(tagBody int) []byte {
	// Three seconds of 128 kbps frames at 48000 Hz: 125 frames of 144 * 128000 / 48000 = 384 bytes.
	audio := make([]byte, 125*384)
	fillFrames(audio, []byte{0xFF, 0xFB, 0x94, 0x00}, 384)

	if tagBody == 0 {
		return audio
	}

	id3 := make([]byte, 10+tagBody)
	copy(id3, "ID3")
	id3[3], id3[4] = 0x03, 0x00 // Version.
	// Synchsafe size.
	id3[6], id3[7], id3[8], id3[9] = byte(tagBody>>21&0x7f), byte(tagBody>>14&0x7f), byte(tagBody>>7&0x7f), byte(tagBody&0x7f)

	return slices.Concat(id3, audio)
}

// fillFrames writes header every length bytes of audio, as consecutive frames with silent payloads.
func fillFrames(audio []byte, header []byte, length int) {
	for i := 0; i+len(header) <= len(audio); i += length {
		copy(audio[i:], header)
	}
}

// buildQuietIntroVBR returns a headerless VBR MP3 whose first 64 KB are 32 kbps frames (104 bytes) and
// the rest 320 kbps (1044 bytes), as an encoder writes a quiet intro. Its average is 172 kbps.
func buildQuietIntroVBR() []byte {
	intro := make([]byte, 104*630)
	fillFrames(intro, []byte{0xFF, 0xFB, 0x10, 0x00}, 104)

	body := make([]byte, 1044*600)
	fillFrames(body, []byte{0xFF, 0xFB, 0xE0, 0x00}, 1044)

	return slices.Concat(intro, body)
}

// buildVBRI returns three seconds of MP3 (MPEG1 Layer III, 48000 Hz) whose VBRI header says 125 frames
// and 72000 bytes, so 192 kbps.
func buildVBRI() []byte {
	audio := make([]byte, 16000)
	fillFrames(audio, []byte{0xFF, 0xFB, 0x94, 0x00}, 384)
	copy(audio[36:], "VBRI")
	binary.BigEndian.PutUint32(audio[46:], 72000)
	binary.BigEndian.PutUint32(audio[50:], 125)

	return audio
}

// buildHeaderlessVBR returns a 32 kbps frame followed by a 320 kbps one (MPEG1 Layer III, 44100 Hz),
// with no VBR header.
func buildHeaderlessVBR() []byte {
	audio := make([]byte, 16000)
	copy(audio, []byte{0xFF, 0xFB, 0x10, 0x00})
	copy(audio[104:], []byte{0xFF, 0xFB, 0xE0, 0x00}) // 144 * 32000 / 44100 = 104 bytes on.

	return audio
}

// buildWAV returns one second of 16-bit stereo PCM at 44100 Hz.
func buildWAV() []byte {
	sampleRate := uint32(44100)
	channels := uint16(2)
	bitsPerSample := uint16(16)
	byteRate := sampleRate * uint32(channels) * uint32(bitsPerSample) / 8 // 176400.

	buf := make([]byte, 0, 44)
	buf = append(buf, "RIFF"...)
	buf = append(buf, 0, 0, 0, 0) // RIFF size (ignored).
	buf = append(buf, "WAVE"...)

	buf = append(buf, "fmt "...)
	fmtSize := make([]byte, 4)
	binary.LittleEndian.PutUint32(fmtSize, 16)
	buf = append(buf, fmtSize...)

	tmp2 := make([]byte, 2)
	binary.LittleEndian.PutUint16(tmp2, 1) // PCM.
	buf = append(buf, tmp2...)
	binary.LittleEndian.PutUint16(tmp2, channels)
	buf = append(buf, tmp2...)

	tmp4 := make([]byte, 4)
	binary.LittleEndian.PutUint32(tmp4, sampleRate)
	buf = append(buf, tmp4...)
	binary.LittleEndian.PutUint32(tmp4, byteRate)
	buf = append(buf, tmp4...)

	binary.LittleEndian.PutUint16(tmp2, channels*bitsPerSample/8) // Block align.
	buf = append(buf, tmp2...)
	binary.LittleEndian.PutUint16(tmp2, bitsPerSample)
	buf = append(buf, tmp2...)

	buf = append(buf, "data"...)
	binary.LittleEndian.PutUint32(tmp4, byteRate) // 1 second of data.
	buf = append(buf, tmp4...)

	return append(buf, make([]byte, byteRate)...)
}

// mp3WithTagBytes returns buildMP3 with tagBody's bytes set to body.
func mp3WithTagBytes(body ...byte) []byte {
	data := buildMP3(len(body))
	copy(data[10:], body)

	return data
}

func TestIsAudioFile(t *testing.T) {
	cases := map[string]bool{
		"song.ogg":  true,
		"SONG.OGG":  true,
		"song.opus": true,
		"song.mp3":  true,
		"song.wav":  true,
		"notes.mid": false,
		"album.jpg": false,
	}

	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			if got := IsAudioFile(name); got != want {
				t.Errorf("IsAudioFile(%q) = %v, want %v", name, got, want)
			}
		})
	}
}

func TestProbe(t *testing.T) {
	tests := []struct {
		name string
		file string
		data []byte
		// want's zero fields aren't checked.
		want     Info
		maxAlloc uint64
		wantErr  bool
	}{
		{name: "Vorbis", file: "song.ogg", data: buildVorbis(), want: Info{Codec: "vorbis", BitrateKBPS: 160, DurationMS: 1000}},
		{name: "Opus", file: "song.opus", data: buildOpus(), want: Info{Codec: "opus", DurationMS: 1000}},
		{name: "MP3 CBR", file: "song.mp3", data: buildMP3(0), want: Info{Codec: "mp3", BitrateKBPS: 128, DurationMS: 3000}},
		{name: "MP3 with ID3", file: "tagged.mp3", data: buildMP3(10), want: Info{BitrateKBPS: 128}},
		// A tag size whose low bits overlap the 10-byte header length must be added, not ORed: here the
		// tag's own bytes look like a frame sync, so starting 2 bytes early misreads the header.
		{name: "MP3 with sync bytes in ID3", file: "sync.mp3", data: mp3WithTagBytes(0xFF, 0xFB), want: Info{BitrateKBPS: 128}},
		// Cover art routinely pushes the ID3 tag past the old 32 KB read window.
		{name: "MP3 with large ID3", file: "art.mp3", data: buildMP3(100 * 1024), want: Info{BitrateKBPS: 128, DurationMS: 3000}},
		// A sync pattern that isn't a valid header (layer 0) is skipped, not fatal.
		{name: "MP3 with junk sync", file: "junk.mp3", data: slices.Concat([]byte{0xFF, 0xE0, 0x00, 0x00}, buildMP3(0)), want: Info{BitrateKBPS: 128, DurationMS: 3000}},
		{name: "MP3 VBRI", file: "vbri.mp3", data: buildVBRI(), want: Info{BitrateKBPS: 192, DurationMS: 3000}},
		// Without a byte count the bitrate would read 0 and skip the quality gate, so the frames are counted.
		{name: "MP3 Xing without bytes", file: "xing.mp3", data: buildXingWithoutBytes(), want: Info{Codec: "mp3", BitrateKBPS: 128, DurationMS: 3000}},
		{name: "MP3 headerless VBR", file: "vbr.mp3", data: buildHeaderlessVBR(), want: Info{BitrateKBPS: 176}},
		// Judged by its intro alone, this would fall under the quality gate.
		{name: "MP3 headerless VBR with quiet intro", file: "intro.mp3", data: buildQuietIntroVBR(), want: Info{BitrateKBPS: 172}},
		// 176400 bytes/s * 8 / 1000 = 1411 kbps.
		{name: "WAV", file: "song.wav", data: buildWAV(), want: Info{Codec: "wav", BitrateKBPS: 1411, DurationMS: 1000}},
		{
			// A fmt chunk size is attacker-controlled; a tiny file mustn't allocate whatever it claims.
			name:     "WAV with huge fmt size",
			file:     "bomb.wav",
			data:     append([]byte("RIFF\x00\x00\x00\x00WAVEfmt "), 0xFF, 0xFF, 0xFF, 0xFF),
			maxAlloc: 1 << 20,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTemp(t, tt.file, tt.data)

			var before, after runtime.MemStats

			runtime.ReadMemStats(&before)

			info, err := Probe(path)

			runtime.ReadMemStats(&after)

			if tt.maxAlloc > 0 {
				if allocated := after.TotalAlloc - before.TotalAlloc; allocated > tt.maxAlloc {
					t.Fatalf("probe allocated %d bytes for a %d-byte file", allocated, len(tt.data))
				}
			}

			if tt.wantErr {
				if err == nil {
					t.Fatal("Probe succeeded, want an error")
				}

				return
			}

			if err != nil {
				t.Fatalf("Probe: %v", err)
			}

			if tt.want.Codec != "" && info.Codec != tt.want.Codec {
				t.Errorf("codec = %q, want %q", info.Codec, tt.want.Codec)
			}

			if tt.want.BitrateKBPS != 0 && info.BitrateKBPS != tt.want.BitrateKBPS {
				t.Errorf("bitrate = %d, want %d", info.BitrateKBPS, tt.want.BitrateKBPS)
			}

			if tt.want.DurationMS != 0 && info.DurationMS != tt.want.DurationMS {
				t.Errorf("duration = %d, want %d", info.DurationMS, tt.want.DurationMS)
			}
		})
	}
}

// buildXingWithoutBytes returns buildMP3 whose first frame carries a Xing header with a frame count and no
// byte count.
func buildXingWithoutBytes() []byte {
	data := buildMP3(0)
	// The tag sits after the 4-byte frame header and the 32-byte MPEG1 stereo side info.
	copy(data[36:], "Xing")
	binary.BigEndian.PutUint32(data[40:], 0x0001) // Flags: frames only.
	binary.BigEndian.PutUint32(data[44:], 125)

	return data
}
