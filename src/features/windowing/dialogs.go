// Package windowing gives the frontend the native file dialogs.
package windowing

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Dialogs opens native open and save dialogs.
type Dialogs struct {
	instance func() *application.App
}

// NewDialogs returns the dialogs of the running application.
func NewDialogs(instance func() *application.App) *Dialogs {
	return &Dialogs{instance: instance}
}

// PickFolder asks for a folder; empty when cancelled.
func (dialogs *Dialogs) PickFolder(title string, directory string) (string, error) {
	dialog := dialogs.instance().Dialog.OpenFile().
		CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).SetTitle(title)
	if directory != "" {
		dialog = dialog.SetDirectory(directory)
	}
	return dialog.PromptForSingleSelection()
}

// PickFile asks for a file; empty when cancelled.
func (dialogs *Dialogs) PickFile(title string, directory string) (string, error) {
	dialog := dialogs.instance().Dialog.OpenFile().CanChooseFiles(true).SetTitle(title)
	if directory != "" {
		dialog = dialog.SetDirectory(directory)
	}
	return dialog.PromptForSingleSelection()
}

// SaveFile asks where to save a file; empty when cancelled.
func (dialogs *Dialogs) SaveFile(title string, directory string, name string) (string, error) {
	dialog := dialogs.instance().Dialog.SaveFile().SetMessage(title).SetFilename(name).CanCreateDirectories(true)
	if directory != "" {
		dialog = dialog.SetDirectory(directory)
	}
	return dialog.PromptForSingleSelection()
}
