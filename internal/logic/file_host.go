package logic

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/gdrive"
	"github.com/robtme/chart-media-manager/pkg/httpclient"
	"github.com/robtme/chart-media-manager/pkg/mediafire"
	"github.com/robtme/chart-media-manager/pkg/mega"
	"github.com/robtme/chart-media-manager/pkg/rhythmverse"
)

const (
	hostDropbox     = "dropbox.com"
	hostGoogleDrive = "drive.google.com"
	hostMediaFire   = "mediafire.com"
	hostMega        = "mega.nz"

	// redirectTimeout bounds following a short link; the download it leads to has no deadline.
	redirectTimeout = 30 * time.Second
)

// manualDownloadRequiredError means a link points somewhere only a browser can download from.
type manualDownloadRequiredError struct {
	url string
}

func (e manualDownloadRequiredError) Error() string {
	return "manual download required: " + e.url
}

// downloadFromChorus downloads a chart from Chorus's mirror and extracts it into destDir.
func (s *Service) downloadFromChorus(ctx context.Context, downloadURL string, destDir string) error {
	if err := os.MkdirAll(destDir, archive.DirMode); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	// Beside destDir, not in it: a stray file there stops ExtractFile lifting a lone top-level folder.
	file, err := os.CreateTemp(filepath.Dir(destDir), ".chorus-download-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(file.Name())

	isHTML, err := httpclient.GetFile(ctx, s.httpClient, downloadURL, file)
	if closeErr := file.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("close download: %w", closeErr)
	}

	if err != nil {
		return fmt.Errorf("download: %w", err)
	}

	if isHTML {
		return httpclient.ErrHTMLPage
	}

	if err = archive.ExtractFile(file.Name(), destDir); err != nil {
		return fmt.Errorf("extract: %w", err)
	}

	return nil
}

// downloadFile downloads link's one file into dir, named as its host names it, or else as title.
func downloadFile(ctx context.Context, client *http.Client, link string, title string, dir string) error {
	file, err := os.Create(filepath.Join(dir, "download"))
	if err != nil {
		return fmt.Errorf("create download file: %w", err)
	}

	hostFileName, isHTML, err := fetchFromHost(ctx, client, link, file)
	if closeErr := file.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("close download: %w", closeErr)
	}

	if err != nil {
		return err
	}

	if isHTML {
		return httpclient.ErrHTMLPage
	}

	// The name comes from the host or remote metadata, so it must not be able to shape the path.
	name := cmp.Or(archive.SafeName(cmp.Or(hostFileName, title)), "download")
	if err = os.Rename(file.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("name download: %w", err)
	}

	return nil
}

// downloadFromHost downloads a song from the file host link points at into destDir. Anything that
// can't be extracted (such as an RB3 package for Onyx) is saved whole, as title when the host names no
// file.
func (s *Service) downloadFromHost(ctx context.Context, link string, title string, destDir string) error {
	// Links from song.ini and remote origins skip the cleaning a RhythmVerse search gives its results.
	link, err := resolveDownloadURL(ctx, s.hostClient, rhythmverse.CleanURL(link))
	if err != nil {
		return err
	}

	if err = os.MkdirAll(destDir, archive.DirMode); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	// Inside destDir, so the download is renamed into place rather than copied across filesystems, and
	// never fills a small tmpfs.
	tempDir, err := os.MkdirTemp(destDir, ".host-download-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	// A Drive or MEGA link can be a folder, which arrives as its files.
	switch downloadHost(link) {
	case hostGoogleDrive:
		if err = gdrive.Download(ctx, s.hostClient, link, tempDir, title); err != nil {
			return fmt.Errorf("download from gdrive: %w", err)
		}
	case hostMega:
		if err = mega.Download(ctx, s.hostClient, link, tempDir); err != nil {
			return fmt.Errorf("download from mega: %w", err)
		}
	default:
		if err = downloadFile(ctx, s.hostClient, link, title, tempDir); err != nil {
			return err
		}
	}

	if err = archive.ExtractDir(tempDir, destDir); err != nil {
		return fmt.Errorf("save download: %w", err)
	}

	return nil
}

// downloadHost returns which supported host serves rawURL, or "" for anywhere else.
func downloadHost(rawURL string) string {
	// Links from before MEGA moved to mega.nz.
	if hostMatches(rawURL, "mega.co.nz") {
		return hostMega
	}

	for _, host := range []string{hostDropbox, hostGoogleDrive, hostMediaFire, hostMega} {
		if hostMatches(rawURL, host) {
			return host
		}
	}

	return ""
}

// dropboxDirectURL turns a Dropbox share link into one that serves the file, and returns the file's
// name from its path. Shared links default to dl=0, a preview page; dl=1 redirects to the file. Both the
// old /s/ and the newer /scl/fi/ forms work this way, and the latter's rlkey must be kept.
func dropboxDirectURL(shareURL string) (string, string, error) {
	u, err := url.Parse(shareURL)
	if err != nil {
		return "", "", fmt.Errorf("parse dropbox link: %w", err)
	}

	query := u.Query()
	query.Set("dl", "1")
	u.RawQuery = query.Encode()

	name := path.Base(u.Path)

	return u.String(), name, nil
}

// fetchFromHost streams a download from link's host into dst, returning the file name the host
// reported, if any, and whether the body is an HTML page.
func fetchFromHost(ctx context.Context, client *http.Client, link string, dst io.Writer) (string, bool, error) {
	switch downloadHost(link) {
	case hostDropbox:
		directURL, name, err := dropboxDirectURL(link)
		if err != nil {
			return "", false, err
		}

		isHTML, err := httpclient.GetFile(ctx, client, directURL, dst)
		if err != nil {
			return "", false, fmt.Errorf("download from dropbox: %w", err)
		}

		return name, isHTML, nil
	case hostMediaFire:
		name, isHTML, err := mediafire.Download(ctx, client, link, dst)
		if err != nil {
			return "", false, fmt.Errorf("download from mediafire: %w", err)
		}

		return name, isHTML, nil
	}

	isHTML, err := httpclient.GetFile(ctx, client, link, dst)
	if err != nil {
		return "", false, fmt.Errorf("download: %w", err)
	}

	return "", isHTML, nil
}

// hostMatches reports whether rawURL's host is domain or one of its subdomains. Only the parsed
// hostname counts, so a domain merely mentioned in the path or query doesn't match.
func hostMatches(rawURL string, domain string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}

	host := strings.ToLower(u.Hostname())

	return host == domain || strings.HasSuffix(host, "."+domain)
}

// resolveDownloadURL follows a short link to the host it points at. HTML from an unsupported host is
// a page a human has to click through. A link that can't be followed is tried as is.
func resolveDownloadURL(ctx context.Context, client *http.Client, link string) (string, error) {
	if downloadHost(link) != "" {
		return link, nil
	}

	ctx, cancel := context.WithTimeout(ctx, redirectTimeout)
	defer cancel()

	finalURL, contentType, err := httpclient.FollowRedirects(ctx, client, link)
	if err != nil {
		// Fetching it directly reports any real failure.
		return link, nil
	}

	if downloadHost(finalURL) == "" && strings.Contains(contentType, "text/html") {
		return "", manualDownloadRequiredError{url: finalURL}
	}

	return finalURL, nil
}
