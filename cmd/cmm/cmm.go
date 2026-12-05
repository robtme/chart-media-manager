package main

import (
	"context"
	"embed"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"

	"github.com/robtme/chart-media-manager/internal/cli"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/spf13/cobra"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

// version is overridden at build time via -ldflags "-X main.version=<tag>".
var version = "vDEV"

// Window sizes in pixels.
const (
	minWindowSize = 600
	windowHeight  = 768
	windowWidth   = 1024
)

//go:embed all:frontend/dist
var assets embed.FS

// canceledFilter drops Wails' log of a binding call the frontend cancelled (a superseded search, a page
// left). Wails logs every failed call as an error, flattening the cause into the message, so the
// message is all there is to go on.
type canceledFilter struct {
	slog.Handler
}

func (f canceledFilter) Handle(ctx context.Context, record slog.Record) error {
	if strings.Contains(record.Message, context.Canceled.Error()) {
		return nil
	}

	return f.Handler.Handle(ctx, record) //nolint:wrapcheck // Simple proxy.
}

func (f canceledFilter) WithAttrs(attrs []slog.Attr) slog.Handler {
	return canceledFilter{f.Handler.WithAttrs(attrs)}
}

func (f canceledFilter) WithGroup(name string) slog.Handler {
	return canceledFilter{f.Handler.WithGroup(name)}
}

// appRoutes serves index.html when the webview navigates to one of the frontend's own routes (/settings,
// /library/x), which have no file behind them, so reloading one (Window.Reload, F5 in WebView2) reloads
// the app instead of a 404 page. Only page loads (Accept: text/html) are rewritten: scripts, fetches and
// the dev server's extensionless modules (/@vite/client) must reach their real handler.
func appRoutes(files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Accept"), "text/html") && path.Ext(r.URL.Path) == "" &&
			!strings.HasPrefix(r.URL.Path, "/wails/") {
			r.URL.Path = "/index.html"
		}

		files.ServeHTTP(w, r)
	})
}

func main() {
	// When relaunched to swap in an update, do only that, before cobra or the DB start. Wails also
	// calls this in application.New, which runs too late here.
	updater.HandleHelperMode()

	// Windows: without this, cobra refuses to run when the app is double-clicked from Explorer.
	cobra.MousetrapHelpText = "" //nolint:reassign // Cobra's documented opt-out.
	cmd := cli.New(version)

	// An interrupt cancels a CLI command's context so deferred cleanup runs; the desktop app restores the default.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// The first signal cancels the context; stopping here restores default handling so a second one kills.
	context.AfterFunc(ctx, stop)

	cmd.Run = func(_ *cobra.Command, _ []string) {
		stop()

		log := cli.Logger()

		db, logicService, err := cli.Open()
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to start logic service")
		}

		defer db.Close()

		app := newApp(logicService, log)
		app.wails = application.New(application.Options{
			Name:         "Chart Media Manager",
			Services:     []application.Service{application.NewService(app)},
			Assets:       application.AssetOptions{Handler: appRoutes(application.AssetFileServerFS(assets))},
			Logger:       slog.New(canceledFilter{application.DefaultLogger(nil).Handler()}),
			MarshalError: marshalError,
			// macOS keeps an app running after its last window closes unless told otherwise.
			Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
			SingleInstance: &application.SingleInstanceOptions{
				// Any fixed UUID; it only has to be unique to this app.
				UniqueID: "f8f27df2-2add-4016-a3fb-27c5c168bb26",
				OnSecondInstanceLaunch: func(application.SecondInstanceData) {
					// Linux can deliver this before the window below exists.
					if app.window == nil {
						return
					}

					app.window.Show()
					app.window.Focus()
				},
			},
		})

		// After New, so the events have somewhere to go; the window picks up the state on load.
		logicService.StartOnyxInstall(func(status model.OnyxStatus) { app.wails.Event.Emit(eventOnyxStatus, status) })
		logicService.OnDownloadsChanged(func() { app.wails.Event.Emit(eventDownloadQueue) })

		if err := app.initUpdater(version); err != nil {
			log.Error().Err(err).Msg("Failed to set up updates")
		}

		app.window = app.wails.Window.NewWithOptions(application.WebviewWindowOptions{
			Title:            "Chart Media Manager",
			MinWidth:         minWindowSize,
			Width:            windowWidth,
			MinHeight:        minWindowSize,
			Height:           windowHeight,
			BackgroundColour: application.NewRGB(0, 0, 0),
			EnableFileDrop:   true,
		})

		// v3 delivers drops to Go only, so hand them to the frontend as an event.
		app.window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
			app.wails.Event.Emit(eventFilesDropped, e.Context().DroppedFiles())
		})

		if err := app.wails.Run(); err != nil {
			log.Error().Err(err).Msg("Failed to run desktop app")
		}
	}

	// Cobra prints the error itself.
	err := cmd.ExecuteContext(ctx)

	stop()

	if err != nil {
		os.Exit(1)
	}
}
