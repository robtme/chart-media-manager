// Package client talks to another CMM instance's sharing and admin HTTP API.
package client

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/fxamacker/cbor/v2"
	"github.com/hashicorp/go-retryablehttp"
	cmmhttp "github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

const (
	// defaultTimeout bounds a metadata request.
	defaultTimeout = 30 * time.Second
	// transferTimeout bounds a bulk transfer; a metadata-sized deadline would cut a large archive.
	transferTimeout = 30 * time.Minute
)

// cborDecoder is built once; building a DecMode per response is wasted work.
var cborDecoder = func() cbor.DecMode {
	decoder, err := cbor.DecOptions{UTF8: cbor.UTF8DecodeInvalid}.DecMode()
	if err != nil {
		panic(err)
	}

	return decoder
}()

// cborEncoder writes times as RFC 3339 strings, which is how the server's schema types them; the default
// unix number fails its validation.
var cborEncoder = func() cbor.EncMode {
	encoder, err := cbor.EncOptions{Time: cbor.TimeRFC3339Nano}.EncMode()
	if err != nil {
		panic(err)
	}

	return encoder
}()

// Client talks to another CMM's sharing and admin API.
type Client struct {
	client *retryablehttp.Client
	url    string
	token  string
}

// NewClient returns a client for the CMM server at url, authenticating with token (a library share
// token or the server admin token).
func NewClient(url string, token string) *Client {
	httpClient := retryablehttp.NewClient()
	httpClient.Logger = nil
	httpClient.CheckRetry = retryTransient
	// Return the final response instead of a generic "giving up" error, so the server's message reaches the caller.
	httpClient.ErrorHandler = retryablehttp.PassthroughErrorHandler

	// No http.Client.Timeout: it caps the whole request including the body read, which cuts off large
	// song archives mid-download. Deadlines are per-request contexts (see makeRequest).
	httpClient.HTTPClient.Timeout = 0

	return &Client{client: httpClient, url: strings.TrimRight(url, "/"), token: token}
}

// do retries GETs through retryablehttp; anything else is sent once, since replaying a create,
// upload or delete could apply it twice.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return c.client.HTTPClient.Do(req) //nolint:wrapcheck // Wrapped by makeRequest.
	}

	retryable, err := retryablehttp.FromRequest(req)
	if err != nil {
		return nil, fmt.Errorf("wrap request: %w", err)
	}

	return c.client.Do(retryable) //nolint:wrapcheck // Wrapped by makeRequest.
}

// makeRequest sends r and decodes a successful response into object, when given. The response is
// returned for callers that need its status or headers.
func (c *Client) makeRequest(ctx context.Context, r request, object any) (*response, error) {
	// A download has no total deadline, so a slow but moving transfer isn't cut: the timer bounds only
	// the wait for response headers and the idle reader the stalls after.
	// The timeout is the cancel cause, so it surfaces as context.DeadlineExceeded, not as a user's stop.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	timedOut := func() { cancel(context.DeadlineExceeded) }

	deadline := time.AfterFunc(cmp.Or(r.timeout, defaultTimeout), timedOut)
	defer deadline.Stop()

	body := io.Reader(bytes.NewReader(nil))

	switch {
	case r.stream != nil:
		body = r.stream
	case r.payload != nil:
		encoded, err := cborEncoder.Marshal(r.payload)
		if err != nil {
			return nil, fmt.Errorf("marshal request: %w", err)
		}

		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, r.method, fmt.Sprintf("%s/%s", c.url, r.endpoint), body)
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}

	maps.Copy(req.Header, r.header)
	req.Header.Set("Accept", cmmhttp.ContentTypeCBOR)
	// Setting this ourselves stops the transport's transparent gzip, so the body is decoded below.
	req.Header.Set("Accept-Encoding", cmmhttp.EncodingTypeZSTD)
	req.Header.Set("Content-Type", cmp.Or(r.contentType, cmmhttp.ContentTypeCBOR))

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	res, err := c.do(req)
	if err != nil {
		return nil, fmt.Errorf("make request: %w", cancelCause(ctx, err))
	}
	defer res.Body.Close()

	if r.sink != nil && res.StatusCode < http.StatusBadRequest {
		deadline.Stop()

		idle, stop := httpclient.IdleReader(res.Body, timedOut)
		defer stop()

		if err = copyBody(r.sink, idle, res.Header.Get("Content-Encoding")); err != nil {
			return nil, cancelCause(ctx, err)
		}

		return &response{header: res.Header, status: res.StatusCode}, nil
	}

	resBody, err := readAllLimited(res.Body)
	if err != nil {
		return nil, cancelCause(ctx, err)
	}

	if resBody, err = decompressBody(resBody, res.Header.Get("Content-Encoding")); err != nil {
		return nil, fmt.Errorf("decode response body: %w", err)
	}

	if res.StatusCode >= http.StatusBadRequest {
		var p problemError
		if unmarshal(resBody, res.Header.Get("Content-Type"), &p) == nil {
			return nil, p
		}

		return nil, fmt.Errorf("request status code %d", res.StatusCode)
	}

	if len(resBody) > 0 && object != nil {
		if err = unmarshal(resBody, res.Header.Get("Content-Type"), object); err != nil {
			return nil, fmt.Errorf("unmarshal response: %w", err)
		}
	}

	return &response{header: res.Header, status: res.StatusCode}, nil
}

// cancelCause returns why ctx ended, when it did, in place of the transport's generic context.Canceled.
func cancelCause(ctx context.Context, err error) error {
	if ctx.Err() == nil {
		return err
	}

	return context.Cause(ctx) //nolint:wrapcheck // The cause is the error to report.
}

// retryTransient retries connection failures and the statuses a proxy or busy server returns
// transiently. A 500 is a server bug that would only repeat, so it fails fast.
func retryTransient(ctx context.Context, resp *http.Response, err error) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err() //nolint:wrapcheck // Passed through to retryablehttp.
	}

	if err != nil {
		return retryablehttp.DefaultRetryPolicy(ctx, resp, err) //nolint:wrapcheck // Passed through to retryablehttp.
	}

	switch resp.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true, nil
	default:
		return false, nil
	}
}

func unmarshal(data []byte, contentType string, v any) error {
	switch contentType {
	case cmmhttp.ContentTypeCBOR, "application/problem+cbor":
		return cborDecoder.Unmarshal(data, v) //nolint:wrapcheck // Callers wrap.
	case cmmhttp.ContentTypeJSON, "application/problem+json":
		return json.Unmarshal(data, v) //nolint:wrapcheck // Callers wrap.
	}

	return fmt.Errorf("unsupported content type: %s", contentType)
}
