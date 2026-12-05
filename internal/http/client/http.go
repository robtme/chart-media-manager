package client

import (
	"bytes"
	"cmp"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	cmmhttp "github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/pkg/model"
)

const (
	// maxBufferedBody bounds a response the client holds in memory, guarding against a compromised or
	// hostile remote host exhausting client memory directly or via a decompression bomb.
	maxBufferedBody = 256 << 20 // 256 MiB.
	// maxResponseBody bounds a response streamed to a sink. Song archives extract under pkg/archive's own
	// budget after this read.
	maxResponseBody = 4 << 30 // 4 GiB.
)

// problemError is the error body the server answers a failed request with.
type problemError struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	Status int `json:"status"`
}

// request is one call to the server. header holds extra request headers. payload, when set, is sent
// CBOR-encoded as the body. stream, when set, is sent instead of payload as is, with contentType: an
// upload too big to buffer. sink, when set, receives a successful response's decoded body instead of
// the response: a song archive too big to hold in memory. timeout is defaultTimeout when zero.
type request struct {
	header      http.Header
	method      string
	endpoint    string
	payload     any
	stream      io.Reader
	contentType string
	sink        io.Writer
	timeout     time.Duration
}

// response is a finished response: its status and headers.
type response struct {
	header http.Header
	status int
}

func (p problemError) Error() string {
	msg := fmt.Sprintf("%s (HTTP %d)", cmp.Or(p.Detail, p.Title), p.Status)

	if len(p.Errors) > 0 {
		messages := make([]string, len(p.Errors))
		for i, e := range p.Errors {
			messages[i] = e.Message
		}

		msg = fmt.Sprintf("%s: %s", msg, strings.Join(messages, "; "))
	}

	return msg
}

// Is reports a server's "Not found" as model.ErrNoResult, as the server maps it, so callers can tell a
// missing row from a failure.
func (p problemError) Is(target error) bool {
	return target == model.ErrNoResult && p.Status == http.StatusBadRequest && p.Detail == cmmhttp.NotFoundDetail
}

// contentReader wraps body in a decoder for its Content-Encoding. Only zstd is requested (see
// makeRequest). The returned func releases the decoder.
func contentReader(body io.Reader, encodingType string) (io.Reader, func(), error) {
	if encodingType == "" || encodingType == "identity" {
		return body, func() {}, nil
	}

	if encodingType != cmmhttp.EncodingTypeZSTD {
		return nil, nil, fmt.Errorf("unsupported content encoding: %s", encodingType)
	}

	zstdReader, err := zstd.NewReader(body)
	if err != nil {
		return nil, nil, fmt.Errorf("decode zstd content: %w", err)
	}

	return zstdReader, zstdReader.Close, nil
}

// copyBody streams a response body to dst, decoding it as decompressBody does, within maxResponseBody.
func copyBody(dst io.Writer, body io.Reader, encodingType string) error {
	reader, closeReader, err := contentReader(body, encodingType)
	if err != nil {
		return err
	}
	defer closeReader()

	n, err := io.Copy(dst, io.LimitReader(reader, maxResponseBody+1))
	if err != nil {
		return fmt.Errorf("read response body: %w", err)
	}

	if n > maxResponseBody {
		return fmt.Errorf("response body exceeds %d byte limit", maxResponseBody)
	}

	return nil
}

// decompressBody decodes a response body according to its Content-Encoding.
func decompressBody(body []byte, encodingType string) ([]byte, error) {
	if len(body) == 0 {
		return body, nil
	}

	reader, closeReader, err := contentReader(bytes.NewReader(body), encodingType)
	if err != nil {
		return nil, err
	}
	defer closeReader()

	return readAllLimited(reader)
}

// readAllLimited reads all of r but fails rather than allocating unbounded memory once the data
// would exceed maxBufferedBody.
func readAllLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBufferedBody+1))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if int64(len(data)) > maxBufferedBody {
		return nil, fmt.Errorf("response body exceeds %d byte limit", maxBufferedBody)
	}

	return data, nil
}
