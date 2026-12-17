package mega

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// b64 encodes b as MEGA does: unpadded URL-safe base64.
func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func TestParseLink(t *testing.T) {
	fileKey := b64(bytes.Repeat([]byte{1}, fileKeySize))
	folderKey := b64(bytes.Repeat([]byte{2}, aesKeySize))

	tests := []struct {
		bad    bool
		folder bool
		handle string
		name   string
		sub    string
		url    string
	}{
		{name: "file", url: "https://mega.nz/file/abc#" + fileKey, handle: "abc"},
		{name: "legacy file", url: "http://mega.nz/#!abc!" + fileKey, handle: "abc"},
		{name: "folder", url: "https://mega.nz/folder/def#" + folderKey, handle: "def", folder: true},
		{name: "folder sub", url: "https://mega.nz/folder/def#" + folderKey + "/folder/sub", handle: "def", folder: true, sub: "sub"},
		{name: "folder file", url: "https://mega.nz/folder/def#" + folderKey + "/file/one", handle: "def", folder: true, sub: "one"},
		{name: "legacy folder", url: "https://mega.nz/#F!def!" + folderKey, handle: "def", folder: true},
		{name: "legacy folder sub", url: "https://mega.nz/#F!def!" + folderKey + "!sub", handle: "def", folder: true, sub: "sub"},
		{name: "legacy folder file", url: "https://mega.nz/#F!def!" + folderKey + "?one", handle: "def", folder: true, sub: "one"},
		{name: "file with folder key", url: "https://mega.nz/file/abc#" + folderKey, bad: true},
		{name: "file without key", url: "https://mega.nz/file/abc", bad: true},
		{name: "no path", url: "https://mega.nz/", bad: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, err := parseLink(tt.url)
			if tt.bad {
				if err == nil {
					t.Fatalf("parseLink = %+v, want an error", l)
				}

				return
			}

			if err != nil || l.handle != tt.handle || l.folder != tt.folder || l.sub != tt.sub {
				t.Fatalf("parseLink = %+v, %v, want handle %q folder %v sub %q", l, err, tt.handle, tt.folder, tt.sub)
			}
		})
	}
}

func TestAPICode(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int
	}{
		{name: "bare code", raw: `-9`, want: -9},
		{name: "code in array", raw: `[-16]`, want: -16},
		{name: "result object", raw: `[{"s":1}]`, want: 0},
		{name: "empty array", raw: `[]`, want: -1},
		{name: "not json", raw: `oops`, want: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, _ := apiCode([]byte(tt.raw)); code != tt.want {
				t.Errorf("apiCode(%s) = %d, want %d", tt.raw, code, tt.want)
			}
		})
	}
}

// A success code with no result is an error, not an index past the end of the results.
func TestCallAPI(t *testing.T) {
	for _, raw := range []string{`0`, `[0]`} {
		t.Run(raw, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(raw)), Request: r}, nil
			})}

			var out struct{}
			if err := callAPI(context.Background(), client, nil, map[string]any{"a": "g"}, &out); err == nil {
				t.Errorf("callAPI(%s) succeeded, want an error", raw)
			}
		})
	}
}

// encryptAttrs builds a node's attributes as MEGA stores them: "MEGA" + JSON, zero padded, AES-CBC.
func encryptAttrs(t *testing.T, key []byte, name string) string {
	t.Helper()

	data := []byte(`MEGA{"n":"` + name + `"}`)
	data = append(data, make([]byte, aes.BlockSize-len(data)%aes.BlockSize)...)

	block, _ := aes.NewCipher(key)
	cipher.NewCBCEncrypter(block, make([]byte, aes.BlockSize)).CryptBlocks(data, data)

	return b64(data)
}

// encryptKey encrypts a node key with the share key (AES-ECB), as the share's "k" entry holds it.
func encryptKey(shareKey []byte, key []byte) string {
	block, _ := aes.NewCipher(shareKey)
	out := slices.Clone(key)

	for i := 0; i < len(out); i += aes.BlockSize {
		block.Encrypt(out[i:i+aes.BlockSize], out[i:i+aes.BlockSize])
	}

	return b64(out)
}

// A share's listing decrypts with the link key, through the shared folder's key entry (the owner's
// comes first), and paths start inside the root or the node a link narrows to.
func TestFolderNodes(t *testing.T) {
	share := bytes.Repeat([]byte{7}, aesKeySize)
	rootKey := bytes.Repeat([]byte{3}, aesKeySize)
	subKey := bytes.Repeat([]byte{4}, aesKeySize)
	fileRaw := append(bytes.Repeat([]byte{5}, aesKeySize), bytes.Repeat([]byte{6}, aesKeySize)...)
	fileAES, _ := fileKey(fileRaw)

	entry := func(key []byte) string {
		return "owner:" + b64([]byte("not-our-key-xxxx")) + "/root:" + encryptKey(share, key)
	}

	listing, _ := json.Marshal([]any{map[string]any{"f": []map[string]any{
		{"h": "root", "p": "owner", "t": nodeFolder, "a": encryptAttrs(t, rootKey, "Pack"), "k": entry(rootKey)},
		{"h": "sub", "p": "root", "t": nodeFolder, "a": encryptAttrs(t, subKey, "Song"), "k": entry(subKey)},
		{"h": "ini", "p": "sub", "t": nodeFile, "s": 6, "a": encryptAttrs(t, fileAES, "song.ini"), "k": entry(fileRaw)},
	}}})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("n") != "share" {
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		_, _ = w.Write(listing)
	}))
	defer server.Close()

	target, _ := url.Parse(server.URL)
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme, r.URL.Host = target.Scheme, target.Host

		return http.DefaultTransport.RoundTrip(r)
	})}

	nodes, err := folderNodes(context.Background(), client, link{handle: "share", key: share, folder: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := folderNodes(context.Background(), client, link{handle: "share", key: bytes.Repeat([]byte{8}, aesKeySize), folder: true}); err == nil {
		t.Error("a wrong link key leaves names undecryptable and should fail")
	}

	ini := nodes["ini"]
	if ini == nil || ini.name != "song.ini" || !bytes.Equal(ini.aesKey, fileAES) {
		t.Fatalf("ini = %+v", ini)
	}

	for sub, want := range map[string]string{"": "Song/song.ini", "sub": "song.ini", "ini": "song.ini"} {
		if got, ok := nodePath(nodes, ini, sub); !ok || got != want {
			t.Errorf("nodePath(sub %q) = %q, %v, want %q", sub, got, ok, want)
		}
	}

	if _, ok := nodePath(nodes, nodes["root"], "sub"); ok {
		t.Error("the root lies outside a link narrowed to sub")
	}
}

func TestDownloadFile(t *testing.T) {
	raw := bytes.Repeat([]byte{9}, fileKeySize)
	key, iv := fileKey(raw)
	plain := []byte("[song]\nname = Test\n")

	block, _ := aes.NewCipher(key)
	encrypted := make([]byte, len(plain))
	cipher.NewCTR(block, iv).XORKeyStream(encrypted, plain)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(encrypted) }))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "Song", "song.ini")
	if err := downloadFile(context.Background(), server.Client(), server.URL, key, iv, dest); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(dest); !bytes.Equal(got, plain) {
		t.Fatalf("decrypted %q, want %q", got, plain)
	}
}

func TestSafeName(t *testing.T) {
	tests := []struct {
		in   string
		name string
		want string
	}{
		{name: "slash", in: "AC/DC", want: "ACDC"},
		{name: "dots", in: "..", want: "_"},
		{name: "empty", in: "", want: "_"},
		{name: "extension", in: "song.ini", want: "song.ini"},
		{name: "backslashes", in: `..\..\x`, want: "....x"},
		{name: "colon", in: "a:b", want: "ab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := safeName(tt.in); got != tt.want {
				t.Errorf("safeName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
