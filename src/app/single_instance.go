//go:build production

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// singleInstance has a second launch show the window already open, then quit.
// Two instances over the same data would fight over the database. One
// over another data directory is a separate application.
func singleInstance(featureServices *services) *application.SingleInstanceOptions {
	root := sha256.Sum256([]byte(filepath.Clean(featureServices.paths.Root)))
	return &application.SingleInstanceOptions{
		UniqueID: "slophaus_" + hex.EncodeToString(root[:8]),
		OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
			// `slophaus <path>` from a terminal opens the folder here.
			for _, path := range pathArguments(data.Args) {
				if repository, err := featureServices.Repositories.Add(context.Background(), path); err == nil {
					featureServices.bus.Publish(eventOpenRepository, openRepositoryEvent{RepositoryID: repository.ID})
				}
			}
			window := featureServices.mainWindow
			if window == nil {
				return
			}
			window.Show()
			if window.IsMinimised() {
				window.UnMinimise()
			}
			window.Focus()
		},
	}
}
