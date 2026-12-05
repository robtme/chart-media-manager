package httpclient

import (
	"context"
	"fmt"
	"net/http"
)

// FollowRedirects resolves rawURL through any redirects of client and returns the final URL and its
// content type.
func FollowRedirects(ctx context.Context, client *http.Client, rawURL string) (string, string, error) {
	resp, err := request(ctx, client, http.MethodHead, rawURL)
	if err == nil && resp.StatusCode >= http.StatusMultipleChoices {
		// The error page for a refused HEAD isn't the file's content type.
		_ = resp.Body.Close()
		err = fmt.Errorf("head returned %s", resp.Status)
	}

	// Some hosts reject HEAD; a 1-byte ranged GET resolves the same redirects.
	if err != nil {
		if resp, err = request(ctx, client, http.MethodGet, rawURL); err != nil {
			return "", "", err
		}
	}
	defer resp.Body.Close()

	// Otherwise a dead link's error page would pass for the resolved file.
	if resp.StatusCode >= http.StatusMultipleChoices {
		return "", "", fmt.Errorf("unexpected status: %s", resp.Status)
	}

	return resp.Request.URL.String(), resp.Header.Get("Content-Type"), nil
}

// request sends one probe of rawURL; a GET asks for a single byte.
func request(ctx context.Context, client *http.Client, method string, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", UserAgent)

	if method == http.MethodGet {
		req.Header.Set("Range", "bytes=0-0")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}

	return resp, nil
}
