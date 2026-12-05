// Package audio probes the codec and average bitrate of Clone Hero audio (Ogg Vorbis/Opus, MP3, WAV) from
// headers, deriving bitrate from size and duration when the header has none.
package audio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Info describes the measured properties of an audio file.
type Info struct {
	// BitrateKBPS is the (average) bitrate in kilobits per second.
	BitrateKBPS int
	// Codec is one of "vorbis", "opus", "mp3" or "wav".
	Codec string
	// DurationMS is the decoded duration in milliseconds (0 if unknown).
	DurationMS int
}

// audioExtensions lists the file extensions recognized by Probe (lowercase, with dot).
var audioExtensions = map[string]bool{
	".mp3":  true,
	".ogg":  true,
	".opus": true,
	".wav":  true,
}

// IsAudioFile reports whether path has a recognized audio extension.
func IsAudioFile(path string) bool {
	return audioExtensions[strings.ToLower(filepath.Ext(path))]
}

// Probe reads path and returns its codec and (average) bitrate.
//
// An Ogg file's codec comes from its bitstream, since .ogg and .opus carry either.
func Probe(path string) (*Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open audio: %w", err)
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat audio: %w", err)
	}

	size := fi.Size()

	switch strings.ToLower(filepath.Ext(path)) {
	case ".ogg", ".opus":
		return probeOgg(f, size)
	case ".mp3":
		return probeMP3(f, size)
	case ".wav":
		return probeWAV(f)
	default:
		return nil, errors.New("unsupported audio format")
	}
}

// bitsToKBPS converts a byte size and duration into an average kbps value.
func bitsToKBPS(size int64, durationMS int) int {
	if durationMS <= 0 {
		return 0
	}

	// Bits per millisecond is kilobits per second.
	return int(size * 8 / int64(durationMS))
}
