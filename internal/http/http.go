package http

import (
	"context"
	"errors"
	"fmt"
	"log" //nolint:depguard // http.Server.ErrorLog requires a *log.Logger.
	"net"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	_ "github.com/danielgtaylor/huma/v2/formats/cbor" // Enables CBOR support within Huma.
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/rs/zerolog"
)

const (
	ContentTypeCBOR  = "application/cbor"
	ContentTypeJSON  = "application/json"
	EncodingTypeGZIP = "gzip"
	EncodingTypeZSTD = "zstd"

	// Huma security scheme names. libraryToken gates the per-library sharing endpoints; adminToken
	// gates the server-level admin API.
	schemeLibraryToken = "libraryToken"
	schemeAdminToken   = "adminToken"

	idleTimeout       = 60 * time.Second
	readHeaderTimeout = 10 * time.Second

	// libraryIDContextKey carries the token-resolved library ID from the auth middleware to handlers.
	libraryIDContextKey contextKey = "libraryID"
)

// Server is the sharing and admin HTTP server. A non-empty address limits share tokens to libraries
// shared on it (see RestrictTo).
type Server struct {
	logger     zerolog.Logger
	logic      domain.Logic
	router     huma.API
	server     *http.Server
	adminToken string
	address    string
}

type contextKey string

// httpLogger adapts http.Server's error log (TLS noise, aborted connections) to zerolog.
type httpLogger struct {
	logger zerolog.Logger
}

// New creates the server. adminToken enables the server-level admin API (/admin/*) when non-empty;
// pass "" to disable it (e.g. the desktop app's per-library sharing).
func New(logger zerolog.Logger, lg domain.Logic, adminToken string) *Server {
	s := &Server{
		logger:     logger.With().Str("layer", "http").Logger(),
		logic:      lg,
		adminToken: adminToken,
	}

	// Multipart parts always spill to temp files, so uploads are imported in place and never held in memory.
	humachi.MultipartMaxMemory = 0 //nolint:reassign // The only knob humachi offers.

	mux := chi.NewMux()
	mux.Use(middleware.Recoverer, limitRequestBody, handleResponseCompression)

	s.router = humachi.New(mux, newHuma(lg.GetVersion()))
	s.router.UseMiddleware(s.authorize)

	s.findVersion()
	s.registerSharingRoutes()

	// Without a token the admin API doesn't exist at all, rather than being advertised and refused.
	if adminToken != "" {
		s.registerAdminRoutes()
	}

	// Built here rather than in Serve so Shutdown never races Serve's goroutine for the field.
	s.server = &http.Server{
		ErrorLog: log.New(&httpLogger{logger: s.logger}, "", 0),
		Handler:  s.router.Adapter(),
		// Guard against Slowloris; no Read/Write timeouts so large song streams/uploads aren't cut off.
		IdleTimeout:       idleTimeout,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	return s
}

// newHuma builds the Huma config with the two bearer security schemes.
func newHuma(version string) huma.Config {
	config := huma.DefaultConfig("Chart Media Manager", version)
	config.CreateHooks = nil // Disable $schema field in responses.
	config.DocsPath = "/docs"
	config.RejectUnknownQueryParameters = true
	config.FieldsOptionalByDefault = true
	bearer := func(description string) *huma.SecurityScheme {
		return &huma.SecurityScheme{Type: "http", Scheme: "bearer", Description: description}
	}

	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		schemeAdminToken:   bearer("Server-level admin token, set via the `serve` command."),
		schemeLibraryToken: bearer("Per-library share token, issued when a library is shared."),
	}

	return config
}

// RestrictTo serves only the libraries shared on address, so a library shared on one interface
// can't be reached through another library's listener. Call it before serving.
func (s *Server) RestrictTo(address string) {
	s.address = address
}

// Handler returns the server's HTTP handler.
func (s *Server) Handler() http.Handler {
	return s.server.Handler
}

// Listen binds address (host:port) up front, so a port in use or a bad IP is reported to the caller
// instead of surfacing later from the serve goroutine.
func (s *Server) Listen(ctx context.Context, address string) (net.Listener, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", address, err)
	}

	return listener, nil
}

// Serve serves on listener until Shutdown.
func (s *Server) Serve(listener net.Listener) error {
	if err := s.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// Close stops the server immediately, dropping in-flight requests.
func (s *Server) Close() error {
	return s.server.Close() //nolint:wrapcheck // Simple proxy.
}

// Shutdown stops the server once in-flight requests finish or ctx ends.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.server.Shutdown(ctx) //nolint:wrapcheck // Simple proxy.
}

func (l *httpLogger) Write(p []byte) (int, error) {
	l.logger.Debug().Msg(string(p))

	return len(p), nil
}

func (s *Server) findVersion() {
	type findVersionResponse struct {
		Body struct {
			Version string `json:"version" doc:"The version of the server." example:"1.0.2"`
		}
	}

	huma.Register(s.router, huma.Operation{
		OperationID: "find-version",
		Summary:     "Get the server version",
		Method:      http.MethodGet,
		Path:        "/version",
	}, func(_ context.Context, _ *struct{}) (*findVersionResponse, error) {
		var response findVersionResponse

		response.Body.Version = s.logic.GetVersion()

		return &response, nil
	})
}
