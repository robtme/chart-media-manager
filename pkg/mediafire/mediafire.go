// Package mediafire downloads files from MediaFire file pages.
package mediafire

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"

	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// downloadLinkPattern finds the direct file link (download<N>.mediafire.com) on a MediaFire file page.
var downloadLinkPattern = regexp.MustCompile(`https?://download[0-9]*\.mediafire\.com/[^"'\s]+`)

// Download streams the file behind a MediaFire file page into dst, returning its file name and whether
// it's an HTML page (see SniffHTML).
func Download(ctx context.Context, client *http.Client, mediafireURL string, dst io.Writer) (string, bool, error) {
	req, err := request(ctx, mediafireURL)
	if err != nil {
		return "", false, err
	}

	page, err := httpclient.Do(client, req)
	if err != nil {
		return "", false, fmt.Errorf("fetch file page: %w", err)
	}

	downloadURL := string(downloadLinkPattern.Find(page))
	if downloadURL == "" {
		return "", false, errors.New("could not find download link in mediafire page")
	}

	if req, err = request(ctx, downloadURL); err != nil {
		return "", false, err
	}

	html, err := httpclient.DownloadFile(client, req, dst)
	if err != nil {
		return "", false, fmt.Errorf("fetch file: %w", err)
	}

	// Direct links end in the file's name (download<N>.mediafire.com/<key>/<id>/<name>).
	var name string
	if u, err := url.Parse(downloadURL); err == nil {
		name = path.Base(u.Path)
	}

	return name, html, nil
}

// request builds a GET for rawURL as a browser, since MediaFire's pages are built for one.
func request(ctx context.Context, rawURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", httpclient.BrowserUserAgent)

	return req, nil
}
