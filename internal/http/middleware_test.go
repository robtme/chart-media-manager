package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

func TestCompressingResponseWriter(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		encoding    string
		status      int
		want        string
	}{
		{name: "json is compressed", contentType: "application/json", encoding: EncodingTypeZSTD, status: http.StatusOK, want: EncodingTypeZSTD},
		{name: "gzip when negotiated", contentType: "application/json", encoding: EncodingTypeGZIP, status: http.StatusOK, want: EncodingTypeGZIP},
		{name: "archives stay uncompressed", contentType: "application/zstd", encoding: EncodingTypeZSTD, status: http.StatusOK},
		{name: "304 has no content encoding", contentType: "application/json", encoding: EncodingTypeZSTD, status: http.StatusNotModified},
		{name: "204 has no content encoding", contentType: "application/json", encoding: EncodingTypeZSTD, status: http.StatusNoContent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			cw := &compressingResponseWriter{ResponseWriter: rr, encoding: tt.encoding}

			cw.Header().Set("Content-Type", tt.contentType)
			cw.WriteHeader(tt.status)

			if tt.status == http.StatusOK {
				if _, err := cw.Write([]byte(`{"a":1}`)); err != nil {
					t.Fatal(err)
				}
			}

			if err := cw.Close(); err != nil {
				t.Fatal(err)
			}

			if got := rr.Header().Get("Content-Encoding"); got != tt.want {
				t.Errorf("Content-Encoding = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNegotiateEncoding(t *testing.T) {
	tests := []struct {
		name   string
		want   string
		values []string
	}{
		{name: "zstd preferred", want: EncodingTypeZSTD, values: []string{"gzip, zstd"}},
		{name: "values combined", want: EncodingTypeGZIP, values: []string{"", "gzip"}},
		{name: "q=0 refuses", want: "", values: []string{"gzip;q=0"}},
		{name: "refused zstd skipped", want: EncodingTypeGZIP, values: []string{"zstd;q=0, gzip;q=0.5"}},
		{name: "no header", want: "", values: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			for _, v := range tt.values {
				header.Add("Accept-Encoding", v)
			}

			if got := negotiateEncoding(header); got != tt.want {
				t.Errorf("negotiateEncoding(%q) = %q, want %q", tt.values, got, tt.want)
			}
		})
	}
}

// A server library's row can carry the server's token, but only the server shares it.
func TestResolveLibraryToken(t *testing.T) {
	server := New(zerolog.Nop(), &mockLogic{
		libraries: []*model.Library{{ID: "mirror", Name: "Mirror", Type: model.LibraryServer, ServerID: "srv", Shared: true, Token: "tok"}},
	}, "")

	if rr := get(server, "/library/manifest?token=tok"); rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body=%q)", rr.Code, rr.Body.String())
	}
}
