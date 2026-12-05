package main

import "github.com/robtme/chart-media-manager/pkg/model"

// GetOnyxStatus returns the state of the Onyx install CMM manages.
func (a *App) GetOnyxStatus() model.OnyxStatus {
	return a.logic.GetOnyxStatus()
}

// RetryOnyx retries a failed Onyx install in the background; the onyxStatus event reports the outcome.
func (a *App) RetryOnyx() {
	a.logic.StartOnyxInstall(nil)
}

// emitOnyxStatus forwards Onyx install changes to the frontend.
func (a *App) emitOnyxStatus(status model.OnyxStatus) {
	a.wails.Event.Emit(eventOnyxStatus, status)
}
