package http

import (
	"compress/gzip"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/klauspost/compress/zstd"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// maxRequestBody guards the server against oversized uploads.
const maxRequestBody = 4 << 30 // 4 GiB.

// compressingResponseWriter picks compression once the handler's headers are known, so tar.zst song
// downloads aren't compressed again.
type compressingResponseWriter struct {
	http.ResponseWriter

	writer   io.Writer
	closer   io.Closer
	encoding string
	chosen   bool
}

// Close finalizes the compressor (if one was chosen).
func (w *compressingResponseWriter) Close() error {
	if w.closer != nil {
		return w.closer.Close() //nolint:wrapcheck // Simple proxy.
	}

	return nil
}

// Flush flushes the compressor (if any) and the underlying writer so streaming responses aren't stalled.
func (w *compressingResponseWriter) Flush() {
	if flusher, ok := w.writer.(interface{ Flush() error }); ok {
		_ = flusher.Flush()
	}

	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Unwrap exposes the underlying writer; Huma's SetReadDeadline walks it.
func (w *compressingResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *compressingResponseWriter) Write(b []byte) (int, error) {
	w.choose()

	return w.writer.Write(b) //nolint:wrapcheck // Simple proxy.
}

func (w *compressingResponseWriter) WriteHeader(status int) {
	// These statuses carry no body, so a compressor would only add a Content-Encoding to nothing.
	if status == http.StatusNoContent || status == http.StatusNotModified {
		w.chosen, w.writer = true, w.ResponseWriter
	}

	w.choose()
	w.ResponseWriter.WriteHeader(status)
}

// choose decides, based on the response Content-Type, whether to wrap the body in a compressor.
func (w *compressingResponseWriter) choose() {
	if w.chosen {
		return
	}

	w.chosen = true
	w.writer = w.ResponseWriter

	if !compressibleContentType(w.Header().Get("Content-Type")) {
		return
	}

	switch w.encoding {
	case EncodingTypeZSTD:
		zstdWriter, err := zstd.NewWriter(w.ResponseWriter, zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithEncoderConcurrency(1))
		if err != nil {
			return
		}

		w.Header().Set("Content-Encoding", EncodingTypeZSTD)
		w.Header().Del("Content-Length")
		w.writer, w.closer = zstdWriter, zstdWriter
	case EncodingTypeGZIP:
		gzipWriter := gzip.NewWriter(w.ResponseWriter)

		w.Header().Set("Content-Encoding", EncodingTypeGZIP)
		w.Header().Del("Content-Length")
		w.writer, w.closer = gzipWriter, gzipWriter
	}
}

// authorize authorizes requests based on the security scheme declared by each operation: adminToken
// (server-level admin token) or libraryToken (per-library share token). Operations declaring neither
// are public.
func (s *Server) authorize(ctx huma.Context, next func(huma.Context)) {
	scheme := requiredScheme(ctx.Operation().Security)
	if scheme == "" {
		next(ctx)

		return
	}

	token := strings.TrimPrefix(ctx.Header("Authorization"), "Bearer ")
	if token == "" && scheme == schemeLibraryToken {
		// Share URLs carry the library token in the query. The server-wide admin token is header-only
		// so it never lands in URL history or proxy logs.
		reqURL := ctx.URL()
		token = reqURL.Query().Get("token")
	}

	if token == "" {
		s.writeErr(ctx, http.StatusUnauthorized, "Missing token")

		return
	}

	switch scheme {
	case schemeAdminToken:
		if subtle.ConstantTimeCompare([]byte(token), []byte(s.adminToken)) != 1 {
			s.writeErr(ctx, http.StatusUnauthorized, "Invalid admin token")

			return
		}

		next(ctx)
	case schemeLibraryToken:
		library, err := s.resolveLibraryToken(ctx.Context(), token)
		if errors.Is(err, model.ErrNoResult) {
			s.writeErr(ctx, http.StatusUnauthorized, "Invalid token")

			return
		}

		if err != nil {
			s.logger.Error().Err(err).Msg("Failed to verify token")
			s.writeErr(ctx, http.StatusServiceUnavailable, "Failed to verify token")

			return
		}

		next(huma.WithContext(ctx, context.WithValue(ctx.Context(), libraryIDContextKey, library.ID)))
	}
}

// compressibleContentType reports whether a response body of the given type is worth compressing.
// Already-compressed payloads (archives, media) are left untouched.
func compressibleContentType(contentType string) bool {
	contentType = strings.ToLower(contentType)

	switch {
	case strings.Contains(contentType, "json"),
		strings.Contains(contentType, "cbor"),
		strings.Contains(contentType, "xml"),
		strings.HasPrefix(contentType, "text/"):
		return true
	default:
		return false
	}
}

// handleResponseCompression compresses responses when the client accepts a supported encoding.
func (s *Server) handleResponseCompression(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")

		encoding := negotiateEncoding(r.Header)
		if encoding == "" {
			next.ServeHTTP(w, r)

			return
		}

		cw := &compressingResponseWriter{ResponseWriter: w, encoding: encoding}
		defer cw.Close()

		next.ServeHTTP(cw, r)
	})
}

// limitRequestBody caps every request body at maxRequestBody.
func limitRequestBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)

		next.ServeHTTP(w, r)
	})
}

// negotiateEncoding picks zstd over gzip from every Accept-Encoding value, treating q=0 as a refusal.
func negotiateEncoding(header http.Header) string {
	accepted := make(map[string]bool)

	for _, value := range header.Values("Accept-Encoding") {
		for part := range strings.SplitSeq(value, ",") {
			name, params, _ := strings.Cut(part, ";")

			if q, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
				if weight, err := strconv.ParseFloat(q, 64); err == nil && weight == 0 {
					continue
				}
			}

			accepted[strings.ToLower(strings.TrimSpace(name))] = true
		}
	}

	switch {
	case accepted[EncodingTypeZSTD]:
		return EncodingTypeZSTD
	case accepted[EncodingTypeGZIP]:
		return EncodingTypeGZIP
	default:
		return ""
	}
}

// requiredScheme returns the first recognized security scheme name an operation declares, or "".
func requiredScheme(security []map[string][]string) string {
	for _, sec := range security {
		if _, ok := sec[schemeAdminToken]; ok {
			return schemeAdminToken
		}

		if _, ok := sec[schemeLibraryToken]; ok {
			return schemeLibraryToken
		}
	}

	return ""
}

// resolveLibraryToken returns the library a share token belongs to, or model.ErrNoResult. It reads
// the libraries on every request, so unsharing or rotating a token revokes access at once.
func (s *Server) resolveLibraryToken(ctx context.Context, token string) (*model.Library, error) {
	libraries, err := s.logic.FindLibraries(ctx)
	if err != nil {
		return nil, fmt.Errorf("find libraries: %w", err)
	}

	for _, lib := range libraries {
		if s.tokenMatches(lib, token) {
			return lib, nil
		}
	}

	return nil, model.ErrNoResult
}

// tokenMatches reports whether the given token authorizes access to the library. A library only
// accepts its token while it is served, so unsharing revokes the token even if its value stays, and
// only on its own address when the server is restricted to one.
func (s *Server) tokenMatches(library *model.Library, token string) bool {
	return library != nil && library.Served() && library.Token != "" &&
		(s.address == "" || ListenAddress(library) == s.address) &&
		subtle.ConstantTimeCompare([]byte(library.Token), []byte(token)) == 1
}

// writeErr writes a problem response, the error shape handlers return and the client parses.
func (s *Server) writeErr(ctx huma.Context, status int, msg string) {
	if err := huma.WriteErr(s.router, ctx, status, msg); err != nil {
		s.logger.Error().Err(err).Msg("Failed to write error response")
	}
}
