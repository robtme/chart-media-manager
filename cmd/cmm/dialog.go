package main

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// jsonFilter limits the settings and manifest file dialogs to JSON files.
var jsonFilter = []application.FileFilter{{DisplayName: "JSON Files (*.json)", Pattern: "*.json"}}

// DirectoryExists lets the UI confirm before creating a new sync directory.
func (a *App) DirectoryExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// OpenInFileBrowser opens a directory in the file browser.
func (a *App) OpenInFileBrowser(directory string) error {
	return a.logic.OpenInFileBrowser(directory)
}

// openJSONPath asks the user for a JSON file to read. It returns an empty path when the user cancels.
func (a *App) openJSONPath(title string) (string, error) {
	path, err := a.wails.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:   title,
		Filters: jsonFilter,
	}).PromptForSingleSelection()

	return path, err //nolint:wrapcheck // Shown to the user as is.
}

// saveJSONPath asks the user where to save a JSON file. It returns an empty path when the user cancels.
func (a *App) saveJSONPath(title string, filename string) (string, error) {
	path, err := a.wails.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:    title,
		Filename: filename,
		Filters:  jsonFilter,
	}).PromptForSingleSelection()

	return path, err //nolint:wrapcheck // Shown to the user as is.
}
