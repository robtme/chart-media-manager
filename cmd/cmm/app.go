package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/internal/logic"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// App binds domain.Logic to the Wails frontend. Methods take Wails' per-call ctx, which the UI can
// cancel; ctx is the app-lifetime context for work that outlives a call (sharing servers).
type App struct {
	ctx    context.Context
	logic  domain.Logic
	logger zerolog.Logger
	wails  *application.App
	window *application.WebviewWindow

	// Shared libraries are served per distinct listen address (host:port), guarded by serversMu.
	servers   map[string]*http.Server
	serversMu sync.Mutex
}

// errorCodes tags the errors the UI acts on, so it checks a code (utils/errors.ts) rather than wording.
var errorCodes = []struct {
	err  error
	code string
}{
	{context.Canceled, "canceled"},
	{model.ErrLibraryPathHasSongs, "libraryPathHasSongs"},
	{logic.ErrSyncDeleteAll, "syncDeletesAll"},
}

// marshalError sends a tagged error's code as the JS rejection's cause; others get Wails' default.
func marshalError(err error) []byte {
	for _, tagged := range errorCodes {
		if errors.Is(err, tagged.err) {
			cause, _ := json.Marshal(map[string]string{"code": tagged.code})

			return cause
		}
	}

	return nil
}

// newApp creates an App.
func newApp(logicService domain.Logic, logger zerolog.Logger) *App {
	return &App{logic: logicService, logger: logger, servers: make(map[string]*http.Server)}
}

// ServiceStartup resumes sharing once Wails is up; ctx lives until shutdown.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error { //nolint:unparam // Wails interface.
	a.ctx = ctx
	a.resumeSharing(ctx)

	return nil
}

// ServiceShutdown stops sharing and the logic service's background work.
func (a *App) ServiceShutdown() error {
	a.shutdownSharing()

	return a.logic.Shutdown()
}

// GetDefaultCloneHeroPath gets the default Clone Hero path.
func (a *App) GetDefaultCloneHeroPath() string {
	return logic.DefaultCloneHeroPath()
}

// GetVersion returns the application version.
func (a *App) GetVersion() string {
	return a.logic.GetVersion()
}

// ProgressEvent is a long operation's progress, sent as the syncProgress, restoreProgress and difficultyProgress events.
type ProgressEvent struct {
	LibraryID string `json:"libraryID"`
	Song      string `json:"song"`
	Current   int    `json:"current"`
	Total     int    `json:"total"`
}

// Events emitted to the frontend.
const (
	eventDifficultyProgress = "difficultyProgress"
	eventDownloadQueue      = "downloadQueue"
	eventFilesDropped       = "filesDropped"
	eventOnyxStatus         = "onyxStatus"
	eventRestoreProgress    = "restoreProgress"
	eventSyncProgress       = "syncProgress"
)

// init registers the events so they get typed payloads in the generated bindings, and Wails checks emits against them.
//
//nolint:gochecknoinits // The binding generator only discovers RegisterEvent calls made from init.
func init() {
	application.RegisterEvent[ProgressEvent](eventSyncProgress)
	application.RegisterEvent[ProgressEvent](eventRestoreProgress)
	application.RegisterEvent[ProgressEvent](eventDifficultyProgress)
	application.RegisterEvent[[]string](eventFilesDropped)
	application.RegisterEvent[model.OnyxStatus](eventOnyxStatus)
	application.RegisterEvent[application.Void](eventDownloadQueue)
}

// progressEmitter forwards a long operation's progress to the frontend as event. The returned done
// func emits a zero-total event that clears the bar, so a failed or cancelled run never leaves it stuck.
func (a *App) progressEmitter(event string, libraryID string) (model.ProgressFunc, func()) {
	progress := func(current int, total int, song string) {
		a.wails.Event.Emit(event, ProgressEvent{LibraryID: libraryID, Song: song, Current: current, Total: total})
	}
	return progress, func() { a.wails.Event.Emit(event, ProgressEvent{LibraryID: libraryID}) }
}
