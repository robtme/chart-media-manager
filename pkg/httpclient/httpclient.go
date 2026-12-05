// Package httpclient builds the HTTP clients used for chart sources and downloads.
package httpclient

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

const (
	// BrowserUserAgent is sent to file hosts whose download pages are built for browsers.
	BrowserUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	// UserAgent identifies CMM to chart sources.
	UserAgent = "chart-media-manager"

	// htmlSniffSize is how much of a body isHTML inspects.
	htmlSniffSize = 2048
	// idleTimeout is how long a download may go without receiving a byte.
	idleTimeout = 2 * time.Minute
	// maxBodySize bounds a response body read into memory.
	maxBodySize = 64 << 20 // 64 MiB.
	// maxDownloadSize bounds the bytes IdleReader passes on, so a host can't fill the disk.
	maxDownloadSize = 4 << 30 // 4 GiB.
	// responseHeaderTimeout is how long a host may take to start answering.
	responseHeaderTimeout = 2 * time.Minute
)

var (
	// ErrHTMLPage means a host answered a song download with an HTML page, such as an error or landing page.
	ErrHTMLPage = errors.New("received an html page instead of a song package")

	errIdleTimeout = fmt.Errorf("no data received for %s", idleTimeout)
	errTooLarge    = fmt.Errorf("download over %d bytes", int64(maxDownloadSize))
)

// CountBytes returns a copy of client that calls count with the bytes of each read from a response
// body, so a caller can track a download through host packages that only take a client.
func CountBytes(client *http.Client, count func(n int64)) *http.Client {
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}

	counted := *client
	counted.Transport = &countingTransport{base: base, count: count}

	return &counted
}

// Do sends req and returns the response body, failing on a non-2xx status. Requests without a
// User-Agent are sent as UserAgent. A body that stalls is cut off like DownloadFile's.
func Do(client *http.Client, req *http.Request) ([]byte, error) {
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()

	resp, err := send(client, req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	idle, stop := IdleReader(resp.Body, cancel)
	defer stop()

	return ReadAll(idle)
}

// DownloadFile is Do for a file: it streams the response body into dst rather than holding it in
// memory, and reports whether the body looks like an HTML page (see isHTML).
func DownloadFile(client *http.Client, req *http.Request, dst io.Writer) (bool, error) {
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()

	resp, err := send(client, req.WithContext(ctx))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	idle, stop := IdleReader(resp.Body, cancel)
	defer stop()

	body, html := SniffHTML(idle)

	if _, err = io.Copy(dst, body); err != nil {
		return false, fmt.Errorf("read response body: %w", err)
	}

	return html, nil
}

// Get fetches rawURL and returns the response body, failing on a non-2xx status.
func Get(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	return Do(client, req)
}

// GetFile is Get for a file, streaming it into dst like DownloadFile.
func GetFile(ctx context.Context, client *http.Client, rawURL string, dst io.Writer) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return false, fmt.Errorf("create request: %w", err)
	}

	return DownloadFile(client, req, dst)
}

// IdleReader returns r wrapped so cancel runs once no bytes arrive for idleTimeout, which aborts a
// stalled download that a request context without a deadline would wait on forever. The wrapper also
// fails a body past maxDownloadSize. Call stop when done.
func IdleReader(r io.Reader, cancel context.CancelFunc) (io.Reader, func()) {
	i := &idleReader{r: r}
	i.timer = time.AfterFunc(idleTimeout, func() {
		i.timedOut.Store(true)
		cancel()
	})

	return i, func() { i.timer.Stop() }
}

// New returns a client with no overall deadline, since http.Client.Timeout would cut off large
// downloads. A host that never answers is caught by responseHeaderTimeout; callers bound short
// requests with a context deadline.
func New() *http.Client {
	transport := &http.Transport{}
	if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = defaultTransport.Clone()
	}

	transport.ResponseHeaderTimeout = responseHeaderTimeout

	return &http.Client{Transport: transport}
}

// ReadAll reads r into memory, failing past maxBodySize.
func ReadAll(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxBodySize+1))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if len(body) > maxBodySize {
		return nil, fmt.Errorf("response body over %d bytes", maxBodySize)
	}

	return body, nil
}

// SniffHTML reports whether r starts like an HTML page, returning a reader that still yields all of r.
// A read error while sniffing resurfaces from the returned reader.
func SniffHTML(r io.Reader) (io.Reader, bool) {
	buffered := bufio.NewReaderSize(r, htmlSniffSize)
	head, _ := buffered.Peek(htmlSniffSize)

	return buffered, isHTML(head)
}

// countingBody calls count with the size of every read.
type countingBody struct {
	io.ReadCloser

	count func(n int64)
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.count(int64(n))
	}

	return n, err //nolint:wrapcheck // io.EOF must pass through unwrapped.
}

// countingTransport wraps each response body in a countingBody.
type countingTransport struct {
	base  http.RoundTripper
	count func(n int64)
}

func (t *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err //nolint:wrapcheck // Simple proxy.
	}

	resp.Body = &countingBody{ReadCloser: resp.Body, count: t.count}

	return resp, nil
}

// idleReader fails reads past maxDownloadSize and cancels its request when reads stall.
type idleReader struct {
	r        io.Reader
	timer    *time.Timer
	read     int64
	timedOut atomic.Bool
}

// Read reads from the wrapped reader, restarting the idle timer on each byte received.
func (i *idleReader) Read(p []byte) (int, error) {
	n, err := i.r.Read(p)
	if n > 0 {
		i.timer.Reset(idleTimeout)

		if i.read += int64(n); i.read > maxDownloadSize {
			return n, errTooLarge
		}
	}

	// The timer cancels the request, which would otherwise surface as "context canceled".
	if err != nil && !errors.Is(err, io.EOF) && i.timedOut.Load() {
		return n, errIdleTimeout
	}

	return n, err //nolint:wrapcheck // A reader passes its errors through, io.EOF included.
}

// isHTML reports whether body looks like an HTML page (an error or landing page) rather than a file.
func isHTML(body []byte) bool {
	start := bytes.ToLower(body[:min(len(body), htmlSniffSize)])

	return bytes.Contains(start, []byte("<!doctype html")) || bytes.Contains(start, []byte("<html"))
}

// send sends req, failing on a non-2xx status. Requests without a User-Agent are sent as UserAgent.
func send(client *http.Client, req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", UserAgent)
	}

	resp, err := client.Do(req) //nolint:gosec // Fetching chart sources' URLs is this package's job.
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("unexpected status: %s", resp.Status)
	}

	return resp, nil
}
