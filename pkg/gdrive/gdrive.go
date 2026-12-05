// Package gdrive downloads public Google Drive files and folders through Drive's public pages, so it
// needs no Google API key.
package gdrive

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

// maxConfirmRetries bounds the virus-scan confirmation round trips for one file.
const maxConfirmRetries = 2

var (
	// confirmTokenPattern finds the token on Drive's older virus-scan warning page that confirms the
	// download.
	confirmTokenPattern = regexp.MustCompile(`confirm=([0-9A-Za-z_-]+)`)
	// downloadFormPattern finds the form the current warning page submits to download anyway; its hidden
	// fields (id, export, confirm, uuid) make up the query.
	downloadFormPattern = regexp.MustCompile(`(?s)<form[^>]+action="([^"]*download[^"]*)"[^>]*>(.*?)</form>`)
	errNotFound         = errors.New("not found or not public")
	// errQuotaExceeded is Drive's per-file limit on recent downloads; it lifts within a day.
	errQuotaExceeded = errors.New("drive's download quota for this file is exceeded, try again later")
	// folderEntryPattern finds each item on a folder's embedded view: its ID, link and name.
	folderEntryPattern = regexp.MustCompile(`(?s)<div class="flip-entry" id="entry-([^"]+)".*?<a href="([^"]+)".*?<div class="flip-entry-title">([^<]*)</div>`)
	hiddenInputPattern = regexp.MustCompile(`<input[^>]+type="hidden"[^>]+name="([^"]+)"[^>]+value="([^"]*)"`)
)

// folderItem is a file or subfolder in a Drive folder.
type folderItem struct {
	id, name string
	folder   bool
}

// Download downloads a public Drive link into dir. A single file is saved as name; a folder's files
// land at their paths.
func Download(ctx context.Context, client *http.Client, downloadURL string, dir string, name string) error {
	u, err := url.Parse(downloadURL)
	if err != nil {
		return fmt.Errorf("parse gdrive url: %w", err)
	}

	id, isFolder := driveID(u)
	if id == "" {
		return fmt.Errorf("no drive file ID in %s", downloadURL)
	}

	// The jar carries Drive's virus-scan confirmation cookie between the two download requests. It sits
	// on a copy, so the caller's client never keeps one download's cookies for the next.
	jar, err := cookiejar.New(nil)
	if err != nil {
		return fmt.Errorf("create cookie jar: %w", err)
	}

	withJar := *client
	withJar.Jar = jar

	if !isFolder {
		isHTML, err := downloadFile(ctx, &withJar, id, filepath.Join(dir, cmp.Or(archive.SafeName(name), "download")))
		if err == nil && isHTML {
			return httpclient.ErrHTMLPage
		}

		// An open?id= link names a folder the same way it names a file, so only a miss falls through.
		if !errors.Is(err, errNotFound) {
			return err
		}
	}

	if err = walkFolder(ctx, &withJar, id, dir, "", map[string]bool{}); err != nil {
		return fmt.Errorf("walk gdrive folder: %w", err)
	}

	return nil
}

// downloadFile fetches one public file into dest, reporting whether it's an HTML file.
func downloadFile(ctx context.Context, client *http.Client, fileID string, dest string) (bool, error) {
	return downloadWithConfirm(ctx, client, "https://drive.google.com/uc?export=download&id="+url.QueryEscape(fileID), dest, 0)
}

// downloadWithConfirm fetches downloadURL into dest, following Drive's virus-scan warning page through
// its confirmation token, and reports whether the file is HTML. A page without a token means the file
// isn't publicly downloadable.
func downloadWithConfirm(ctx context.Context, client *http.Client, downloadURL string, dest string, depth int) (bool, error) {
	if depth > maxConfirmRetries {
		return false, errors.New("too many GDrive download retries")
	}

	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	resp, err := get(reqCtx, client, downloadURL)
	if err != nil {
		return false, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()

	idle, stop := httpclient.IdleReader(resp.Body, cancel)
	defer stop()

	reader, isHTML := httpclient.SniffHTML(idle)

	// Drive serves the file itself as an attachment, so an HTML file in a song folder isn't mistaken
	// for the warning page.
	if resp.Header.Get("Content-Disposition") != "" || !isHTML {
		if err = archive.WriteFile(dest, reader); err != nil {
			return false, fmt.Errorf("save download: %w", err)
		}

		return isHTML, nil
	}

	body, err := httpclient.ReadAll(reader)
	if err != nil {
		return false, fmt.Errorf("read download: %w", err)
	}

	next := formDownloadURL(downloadURL, body)
	if next == "" {
		if bytes.Contains(body, []byte("Quota exceeded")) {
			return false, errQuotaExceeded
		}

		confirmToken := extractConfirmToken(body)
		if confirmToken == "" {
			return false, errors.New("drive returned a page instead of the file")
		}

		u, err := url.Parse(downloadURL)
		if err != nil {
			return false, fmt.Errorf("parse download url: %w", err)
		}

		q := u.Query()
		q.Set("confirm", confirmToken)
		u.RawQuery = q.Encode()
		next = u.String()
	}

	// The warning page is done: stop its idle timer and connection so the retry runs on the caller's ctx.
	stop()
	_ = resp.Body.Close()

	return downloadWithConfirm(ctx, client, next, dest, depth+1)
}

// driveID returns the file or folder ID from a Drive link (/file/d/<id>, /drive/folders/<id> or
// ?id=<id>) and whether it names a folder.
func driveID(u *url.URL) (string, bool) {
	parts := strings.Split(u.Path, "/")

	for i, part := range parts[:len(parts)-1] {
		switch part {
		case "d":
			return parts[i+1], false
		case "folders":
			return parts[i+1], true
		}
	}

	return u.Query().Get("id"), false
}

// formDownloadURL returns where a warning page's download form submits, resolved against the page's
// URL, or "" when the page has no such form.
func formDownloadURL(pageURL string, body []byte) string {
	form := downloadFormPattern.FindSubmatch(body)
	if form == nil {
		return ""
	}

	base, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}

	action, err := base.Parse(html.UnescapeString(string(form[1])))
	if err != nil {
		return ""
	}

	query := url.Values{}
	for _, input := range hiddenInputPattern.FindAllSubmatch(form[2], -1) {
		query.Set(html.UnescapeString(string(input[1])), html.UnescapeString(string(input[2])))
	}

	action.RawQuery = query.Encode()

	return action.String()
}

// extractConfirmToken returns the confirmation token on a warning page, or "" when it has none.
func extractConfirmToken(body []byte) string {
	if matches := confirmTokenPattern.FindSubmatch(body); len(matches) > 1 {
		return string(matches[1])
	}

	return ""
}

// get requests rawURL as a browser, failing on a non-2xx status. The caller closes the body.
func get(ctx context.Context, client *http.Client, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", httpclient.BrowserUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()

		return nil, errNotFound
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("unexpected status: %s", resp.Status)
	}

	return resp, nil
}

// listFolder lists a public folder through Drive's embedded folder view, which needs no API key and
// isn't paged. Docs and other Google-native items have no file to download, so they're left out;
// uploaders often leave a README Doc beside the song.
func listFolder(ctx context.Context, client *http.Client, folderID string) ([]folderItem, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	resp, err := get(ctx, client, "https://drive.google.com/embeddedfolderview?id="+url.QueryEscape(folderID))
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	defer resp.Body.Close()

	idle, stop := httpclient.IdleReader(resp.Body, cancel)
	defer stop()

	body, err := httpclient.ReadAll(idle)
	if err != nil {
		return nil, fmt.Errorf("read listing: %w", err)
	}

	var items []folderItem

	for _, entry := range folderEntryPattern.FindAllSubmatch(body, -1) {
		link := html.UnescapeString(string(entry[2]))
		folder := strings.Contains(link, "/drive/folders/")

		if !folder && !strings.Contains(link, "/file/d/") {
			continue
		}

		items = append(items, folderItem{id: string(entry[1]), name: html.UnescapeString(string(entry[3])), folder: folder})
	}

	return items, nil
}

// walkFolder downloads every file under folderID to its path under root. A file that fails to download
// fails the folder, so a song never arrives with missing stems.
func walkFolder(ctx context.Context, client *http.Client, folderID string, root string, currentPath string, seen map[string]bool) error {
	items, err := listFolder(ctx, client, folderID)
	if err != nil {
		return err
	}

	for _, item := range items {
		// Drive allows "/" in names, which would otherwise add a directory level; SafeName keeps the rest
		// of a remote name from shaping the path.
		name := archive.SafeName(strings.ReplaceAll(item.name, "/", "_"))
		if name == "" {
			continue
		}

		itemPath := path.Join(currentPath, name)

		// A repeated name would overwrite the earlier file.
		if seen[itemPath] {
			return fmt.Errorf("duplicate name %s in folder", itemPath)
		}

		seen[itemPath] = true

		if item.folder {
			if err = walkFolder(ctx, client, item.id, root, itemPath, seen); err != nil {
				return err
			}

			continue
		}

		if _, err = downloadFile(ctx, client, item.id, filepath.Join(root, filepath.FromSlash(itemPath))); err != nil {
			return fmt.Errorf("download %s: %w", itemPath, err)
		}
	}

	return nil
}
