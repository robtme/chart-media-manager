package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// wavFmtSize is the PCM fmt chunk prefix that holds the byte rate.
const wavFmtSize = 16

// probeWAV reads the fmt chunk to derive the bitrate from the byte rate.
func probeWAV(f *os.File) (*Info, error) { //nolint:gocognit // One chunk loop over the RIFF layout.
	header := make([]byte, 12)
	if _, err := io.ReadFull(f, header); err != nil {
		return nil, fmt.Errorf("read wav header: %w", err)
	}

	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		return nil, errors.New("not a RIFF/WAVE file")
	}

	// Walk chunks until we find "fmt " (and "data" for duration).
	var byteRate, dataSize uint32

	chunkHeader := make([]byte, 8)

	for {
		if _, err := io.ReadFull(f, chunkHeader); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}

			return nil, fmt.Errorf("read wav chunk: %w", err)
		}

		id := string(chunkHeader[0:4])
		size := binary.LittleEndian.Uint32(chunkHeader[4:8])

		// Chunks are word-aligned, so odd sizes carry a pad byte.
		padded := int64(size) + int64(size%2)

		switch id {
		case "fmt ":
			// The size comes from the file; real fmt chunks are 16-40 bytes, so only the 16 that hold the
			// byte rate are read and the rest skipped, never allocated.
			if size < wavFmtSize {
				return nil, errors.New("short wav fmt chunk")
			}

			var fmtBuf [wavFmtSize]byte
			if _, err := io.ReadFull(f, fmtBuf[:]); err != nil {
				return nil, fmt.Errorf("read wav fmt chunk: %w", err)
			}

			byteRate = binary.LittleEndian.Uint32(fmtBuf[8:12])

			if _, err := f.Seek(padded-wavFmtSize, io.SeekCurrent); err != nil {
				return nil, fmt.Errorf("skip wav fmt chunk: %w", err)
			}
		case "data":
			dataSize = size

			if byteRate != 0 {
				goto done
			}

			if _, err := f.Seek(padded, io.SeekCurrent); err != nil {
				return nil, fmt.Errorf("skip wav data chunk: %w", err)
			}
		default:
			if _, err := f.Seek(padded, io.SeekCurrent); err != nil {
				return nil, fmt.Errorf("skip wav chunk: %w", err)
			}
		}
	}

done:
	if byteRate == 0 {
		return nil, errors.New("missing wav fmt chunk")
	}

	durationMS := 0
	if dataSize > 0 {
		durationMS = int((int64(dataSize) * 1000) / int64(byteRate))
	}

	return &Info{
		Codec:       "wav",
		BitrateKBPS: int(byteRate) * 8 / 1000,
		DurationMS:  durationMS,
	}, nil
}
