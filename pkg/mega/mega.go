// Package mega downloads public MEGA files and folders through MEGA's public API.
package mega

import (
	"bytes"
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"github.com/robtme/chart-media-manager/pkg/httpclient"
)

const (
	// aesKeySize is MEGA's AES-128 key; a folder link carries one, a file link two halves of one
	// (fileKeySize), the second also holding the CTR nonce and MAC.
	aesKeySize = 16
	// apiRetries bounds retries of EAGAIN (-3), which MEGA's API returns routinely under load.
	apiRetries   = 4
	apiRetryWait = time.Second
	apiURL       = "https://g.api.mega.co.nz/cs"
	fileKeySize  = 2 * aesKeySize
	nodeFile     = 0
	nodeFolder   = 1
)

// apiErrors names MEGA's API error codes that a public download can hit.
var apiErrors = map[int]string{
	-2:  "invalid link",
	-3:  "temporarily busy, try again",
	-6:  "unavailable",
	-9:  "not found (deleted, or the link is wrong)",
	-11: "access denied",
	-16: "taken down",
	-17: "over transfer quota, try again later",
	-18: "temporarily unavailable, try again",
}

// apiSeq numbers API requests; MEGA expects a fresh id on each.
var apiSeq atomic.Int64

// link is a parsed public MEGA link: a file, or a folder optionally narrowed to one node inside it.
type link struct {
	folder bool
	handle string
	key    []byte
	sub    string
}

// node is a file or folder inside a folder link, with its decrypted key.
type node struct {
	Attrs  string `json:"a"`
	Handle string `json:"h"`
	Key    string `json:"k"`
	Parent string `json:"p"`
	Type   int    `json:"t"`
	aesKey []byte
	iv     []byte
	name   string
}

// Download downloads a public MEGA link into dir: its file, or its folder's files at their paths.
func Download(ctx context.Context, client *http.Client, megaURL string, dir string) error {
	l, err := parseLink(megaURL)
	if err != nil {
		return err
	}

	if !l.folder {
		attrsKey, iv := fileKey(l.key)

		var file struct {
			Attrs string `json:"at"`
			URL   string `json:"g"`
		}

		if err = callAPI(ctx, client, nil, map[string]any{"a": "g", "g": 1, "p": l.handle, "ssl": 1}, &file); err != nil {
			return err
		}

		name, err := decryptName(file.Attrs, attrsKey)
		if err != nil {
			return err
		}

		return downloadFile(ctx, client, file.URL, attrsKey, iv, filepath.Join(dir, safeName(name)))
	}

	nodes, err := folderNodes(ctx, client, l)
	if err != nil {
		return err
	}

	seen := make(map[string]bool, len(nodes))

	for _, n := range nodes {
		rel, ok := nodePath(nodes, n, l.sub)
		if !ok || n.Type != nodeFile {
			continue
		}

		// A repeated name would overwrite the earlier file.
		if seen[rel] {
			return fmt.Errorf("duplicate name %s in folder", rel)
		}

		seen[rel] = true

		var file struct {
			URL string `json:"g"`
		}

		if err = callAPI(ctx, client, url.Values{"n": {l.handle}}, map[string]any{"a": "g", "g": 1, "n": n.Handle, "ssl": 1}, &file); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}

		if err = downloadFile(ctx, client, file.URL, n.aesKey, n.iv, filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
	}

	return nil
}

// apiCode returns the error code a response carries (a bare number, for the request or its one
// command), or 0 with the results.
func apiCode(raw []byte) (int, []json.RawMessage) {
	var code int
	if json.Unmarshal(raw, &code) == nil {
		return code, nil
	}

	var results []json.RawMessage
	if json.Unmarshal(raw, &results) != nil || len(results) == 0 {
		return -1, nil
	}

	if json.Unmarshal(results[0], &code) == nil {
		return code, nil
	}

	return 0, results
}

// callAPI sends one command to MEGA's API, retrying while it reports EAGAIN.
func callAPI(ctx context.Context, client *http.Client, query url.Values, command any, out any) error {
	body, err := json.Marshal([]any{command})
	if err != nil {
		return fmt.Errorf("marshal command: %w", err)
	}

	if query == nil {
		query = url.Values{}
	}

	for attempt := 0; ; attempt++ {
		query.Set("id", strconv.FormatInt(apiSeq.Add(1), 10))

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL+"?"+query.Encode(), bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}

		raw, err := httpclient.Do(client, req)
		if err != nil {
			return fmt.Errorf("api request: %w", err)
		}

		code, results := apiCode(raw)
		if code == -3 && attempt < apiRetries {
			select {
			case <-ctx.Done():
				return fmt.Errorf("api request: %w", ctx.Err())
			case <-time.After(apiRetryWait << attempt):
			}

			continue
		}

		if code != 0 {
			return fmt.Errorf("%s (%d)", cmp.Or(apiErrors[code], "error"), code)
		}

		// A bare 0 (or [0]) reports success with no result to decode.
		if len(results) == 0 {
			return errors.New("empty response")
		}

		if err = json.Unmarshal(results[0], out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}

		return nil
	}
}

// decodeBase64 decodes MEGA's unpadded URL-safe base64.
func decodeBase64(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil, fmt.Errorf("decode base64: %w", err)
	}

	return b, nil
}

// decryptName decrypts a node's attributes (AES-CBC, zero IV) and returns its name.
func decryptName(attrs string, key []byte) (string, error) {
	data, err := decodeBase64(attrs)
	if err != nil || len(data)%aes.BlockSize != 0 {
		return "", errors.New("unreadable attributes")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create cipher: %w", err)
	}

	cipher.NewCBCDecrypter(block, make([]byte, aes.BlockSize)).CryptBlocks(data, data)

	data = bytes.TrimRight(data, "\x00")
	if !bytes.HasPrefix(data, []byte("MEGA")) {
		return "", errors.New("wrong key for attributes")
	}

	var parsed struct {
		Name string `json:"n"`
	}

	if err = json.Unmarshal(data[len("MEGA"):], &parsed); err != nil || parsed.Name == "" {
		return "", errors.New("unreadable attributes")
	}

	return parsed.Name, nil
}

// downloadFile downloads an encrypted file and decrypts it (AES-CTR) into dest.
func downloadFile(ctx context.Context, client *http.Client, fileURL string, key []byte, iv []byte, dest string) error {
	block, err := aes.NewCipher(key)
	if err != nil {
		return fmt.Errorf("create cipher: %w", err)
	}

	if err = os.MkdirAll(filepath.Dir(dest), archive.DirMode); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, archive.FileMode)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}

	// StreamWriter.Close closes out.
	dst := cipher.StreamWriter{S: cipher.NewCTR(block, iv), W: out}

	if _, err = httpclient.GetFile(ctx, client, fileURL, dst); err != nil {
		return errors.Join(fmt.Errorf("download: %w", err), dst.Close())
	}

	if err = dst.Close(); err != nil {
		return fmt.Errorf("close file: %w", err)
	}

	return nil
}

// fileKey splits a file's key into its AES key (both halves XORed) and the CTR nonce, the second half's
// first 8 bytes; the CTR counter starts at zero.
func fileKey(k []byte) ([]byte, []byte) {
	aesKey := make([]byte, aesKeySize)
	for i := range aesKey {
		aesKey[i] = k[i] ^ k[i+aesKeySize]
	}

	iv := make([]byte, aes.BlockSize)
	copy(iv, k[aesKeySize:aesKeySize+aes.BlockSize/2])

	return aesKey, iv
}

// folderNodes lists a folder link's nodes with their keys and names decrypted.
func folderNodes(ctx context.Context, client *http.Client, l link) (map[string]*node, error) {
	var listing struct {
		Nodes []*node `json:"f"`
	}

	if err := callAPI(ctx, client, url.Values{"n": {l.handle}}, map[string]any{"a": "f", "c": 1, "r": 1, "ca": 1}, &listing); err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(l.key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}

	inShare := make(map[string]bool, len(listing.Nodes))
	for _, n := range listing.Nodes {
		inShare[n.Handle] = true
	}

	nodes := make(map[string]*node, len(listing.Nodes))

	for _, n := range listing.Nodes {
		key, err := decodeBase64(shareKey(n.Key, inShare))
		if err != nil || len(key)%aes.BlockSize != 0 {
			continue
		}

		for i := 0; i < len(key); i += aes.BlockSize {
			block.Decrypt(key[i:i+aes.BlockSize], key[i:i+aes.BlockSize])
		}

		switch {
		case n.Type == nodeFile && len(key) == fileKeySize:
			n.aesKey, n.iv = fileKey(key)
		case n.Type == nodeFolder && len(key) == aesKeySize:
			n.aesKey = key
		default:
			continue
		}

		// A skipped file would arrive missing from a download that reports success, and the wrong link
		// key shows up here too.
		if n.name, err = decryptName(n.Attrs, n.aesKey); err != nil {
			return nil, err
		}

		nodes[n.Handle] = n
	}

	return nodes, nil
}

// nodePath returns n's path inside the folder link's root, or inside sub when the link narrows to it,
// and false when n lies outside it. The root (or sub) folder itself isn't a path level, so a folder
// holding one archive arrives as a single file for Download to extract.
func nodePath(nodes map[string]*node, n *node, sub string) (string, bool) {
	if n.Handle == sub {
		return safeName(n.name), true
	}

	var parts []string

	for cur := n; cur != nil; cur = nodes[cur.Parent] {
		if cur.Handle == sub || sub == "" && nodes[cur.Parent] == nil {
			return path.Join(parts...), true
		}

		parts = append([]string{safeName(cur.name)}, parts...)
	}

	return "", false
}

// parseLink reads every public link shape: /file/H#K, /folder/H#K (with an optional /folder/S or
// /file/S narrowing it), and the older #!H!K and #F!H!K[!S].
func parseLink(raw string) (link, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return link{}, fmt.Errorf("parse link: %w", err)
	}

	var l link
	var key string

	linkPath := strings.Trim(u.Path, "/")

	switch {
	case strings.HasPrefix(linkPath, "file/"):
		l.handle, key = strings.TrimPrefix(linkPath, "file/"), u.Fragment
	case strings.HasPrefix(linkPath, "folder/"):
		l.folder, l.handle = true, strings.TrimPrefix(linkPath, "folder/")
		// The fragment is the key, then optionally /folder/S or /file/S.
		var rest string
		key, rest, _ = strings.Cut(u.Fragment, "/")
		_, l.sub, _ = strings.Cut(rest, "/")
	case strings.HasPrefix(u.Fragment, "!"):
		l.handle, key, _ = strings.Cut(u.Fragment[1:], "!")
	case strings.HasPrefix(u.Fragment, "F!"):
		var rest string
		l.folder = true
		l.handle, rest, _ = strings.Cut(u.Fragment[2:], "!")
		// The node narrowed to follows the key after "!" or "?".
		if i := strings.IndexAny(rest, "!?"); i >= 0 {
			key, l.sub = rest[:i], rest[i+1:]
		} else {
			key = rest
		}
	}

	if l.key, err = decodeBase64(key); err != nil || l.handle == "" || strings.Contains(l.handle, "/") {
		return link{}, errors.New("not a public mega link")
	}

	want := fileKeySize
	if l.folder {
		want = aesKeySize
	}

	if len(l.key) != want {
		return link{}, fmt.Errorf("link key is %d bytes, want %d", len(l.key), want)
	}

	return l, nil
}

// safeName keeps a node name to one path element that is valid on every OS.
func safeName(name string) string {
	return cmp.Or(archive.SafeName(name), "_")
}

// shareKey picks a node's key encrypted for the shared folder. k lists "owner:key" entries joined by
// "/"; the owner account's entry comes first but only the shared folder's decrypts with the link key.
func shareKey(k string, inShare map[string]bool) string {
	for entry := range strings.SplitSeq(k, "/") {
		if owner, key, ok := strings.Cut(entry, ":"); ok && inShare[owner] {
			return key
		}
	}

	return ""
}
