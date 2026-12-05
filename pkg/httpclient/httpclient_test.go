package httpclient

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsHTML(t *testing.T) {
	tests := []struct {
		name string
		body []byte
		want bool
	}{
		{"html tag", []byte("<html><body>hi</body></html>"), true},
		{"doctype", []byte("<!DOCTYPE html><html>hi</html>"), true},
		{"zip", []byte("PK\x03\x04somezipcontent"), false},
		{"sng", []byte("SNGPKG\x00\x00"), false},
		{"empty", []byte(""), false},
		{"too short", []byte("too short"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isHTML(tt.body); got != tt.want {
				t.Errorf("isHTML(%q) = %v, want %v", string(tt.body), got, tt.want)
			}
		})
	}
}

// Sniffing consumes nothing: the returned reader still yields the whole body.
func TestSniffHTML(t *testing.T) {
	body := "<html>" + strings.Repeat("x", 5000)

	r, isHTML := SniffHTML(strings.NewReader(body))
	got, err := io.ReadAll(r)

	if !isHTML || err != nil || string(got) != body {
		t.Fatalf("SniffHTML = %v, %v, %d bytes; want true, nil, %d bytes", isHTML, err, len(got), len(body))
	}
}

// Every byte read from a response body reaches count, however the body is read.
func TestCountBytes(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "body", body: "song bytes"},
		{name: "empty body", body: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			var total int64

			client := CountBytes(server.Client(), func(n int64) { total += n })
			if _, err := GetFile(t.Context(), client, server.URL, io.Discard); err != nil {
				t.Fatal(err)
			}

			if total != int64(len(tt.body)) {
				t.Errorf("counted %d bytes, want %d", total, len(tt.body))
			}
		})
	}
}

func TestDo(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		want    string
		wantErr bool
	}{
		{name: "ok", status: http.StatusOK, body: "hello", want: "hello"},
		{name: "partial content", status: http.StatusPartialContent, body: "he", want: "he"},
		{name: "server error", status: http.StatusInternalServerError, body: "oops", wantErr: true},
		{name: "oversize body", status: http.StatusOK, body: strings.Repeat("x", maxBodySize+1), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer server.Close()

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
			if err != nil {
				t.Fatal(err)
			}

			got, err := Do(server.Client(), req)
			if (err != nil) != tt.wantErr || string(got) != tt.want {
				t.Errorf("Do = %q, %v; want %q, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestIdleReader(t *testing.T) {
	r, stop := IdleReader(&zeroReader{}, func() {})
	defer stop()

	if _, err := io.Copy(io.Discard, r); !errors.Is(err, errTooLarge) {
		t.Fatalf("io.Copy error = %v, want %v", err, errTooLarge)
	}
}

// zeroReader yields zeros forever.
type zeroReader struct{}

func (*zeroReader) Read(p []byte) (int, error) { return len(p), nil }
