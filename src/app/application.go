// Package app owns the application lifecycle: it creates the Wails
// application, wires the feature services and opens the main window. It holds
// no business logic.
package app

import (
	"context"
	"embed"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"slophaus/src/domain"
	"slophaus/src/features/updates"
	"slophaus/src/features/windowing"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/executablelookup"
)

const (
	applicationName        = "Slophaus"
	applicationDescription = "A desktop Git client"

	mainWindowTitle     = "Slophaus"
	mainWindowWidth     = 1440
	mainWindowHeight    = 900
	mainWindowMinWidth  = 960
	mainWindowMinHeight = 600

	// titleBarHeight is --title-bar-height of the frontend's styles.
	titleBarHeight = 52
)

// Run creates the Wails application and blocks until the last window is
// closed. A path given on the command line is opened as a repository.
func Run(frontendAssets embed.FS, arguments []string) error {
	if err := executablelookup.ApplySearchPath(); err != nil {
		return err
	}
	featureServices, err := newServices()
	if err != nil {
		return err
	}
	defer featureServices.shutdown()
	featureServices.Application.pendingPaths = pathArguments(arguments)

	instance := application.New(application.Options{
		Name:           applicationName,
		Description:    applicationDescription,
		SingleInstance: singleInstance(featureServices),
		Services:       featureServices.boundServices(),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontendAssets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	featureServices.instance = instance

	window := instance.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            mainWindowTitle,
		Width:            mainWindowWidth,
		Height:           mainWindowHeight,
		MinWidth:         mainWindowMinWidth,
		MinHeight:        mainWindowMinHeight,
		BackgroundColour: application.NewRGB(22, 24, 29),
		// Windows keeps its own title bar with the window buttons; macOS
		// draws the web title bar under its traffic lights.
		Frameless: false,
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
			TitleBar: application.MacTitleBarHiddenInsetUnified,
		},
		URL:            "/",
		EnableFileDrop: true,
	})
	featureServices.mainWindow = window
	forwardEventsToFrontend(featureServices.bus, instance)
	forwardDroppedFolders(featureServices, window)
	window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		featureServices.bus.Publish(eventWindowFocused, struct{}{})
	})
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			windowing.DragFromBackground(window.NativeWindow(), titleBarHeight)
		})
	})
	return instance.Run()
}

// eventWindowFocused tells the frontend to check the repository in front.
const eventWindowFocused = "window:focused"

func pathArguments(arguments []string) []string {
	paths := []string{}
	for _, argument := range arguments {
		if information, err := os.Stat(argument); err == nil && information.IsDir() {
			if absolute, err := filepath.Abs(argument); err == nil {
				paths = append(paths, absolute)
			}
		}
	}
	return paths
}

// forwardEventsToFrontend emits every event of the bus to the frontend under
// the same name.
func forwardEventsToFrontend(bus *eventbus.Bus, instance *application.App) {
	bus.SubscribeAll(func(event eventbus.Event) {
		instance.Event.Emit(event.Name, event.Payload)
	})
}

// forwardDroppedFolders adds folders dropped on the window as repositories.
func forwardDroppedFolders(featureServices *services, window *application.WebviewWindow) {
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		for _, path := range event.Context().DroppedFiles() {
			if information, err := os.Stat(path); err == nil && information.IsDir() {
				if repository, err := featureServices.Repositories.Add(context.Background(), path); err == nil {
					featureServices.bus.Publish(eventOpenRepository, openRepositoryEvent{RepositoryID: repository.ID})
				}
			}
		}
	})
}

const eventOpenRepository = "repository:open"

type openRepositoryEvent struct {
	RepositoryID string `json:"repositoryId"`
}

// ApplicationService answers questions about the application itself.
type ApplicationService struct {
	services     *services
	pendingPaths []string
}

// Version returns the version of Slophaus.
func (service *ApplicationService) Version() string {
	return updates.Version
}

// DataDirectory returns the folder Slophaus keeps its files in.
func (service *ApplicationService) DataDirectory() string {
	return service.services.paths.Root
}

// TakeLaunchRepositories registers the folders given on the command line
// and returns their identifiers, once.
func (service *ApplicationService) TakeLaunchRepositories(ctx context.Context) []string {
	identifiers := []string{}
	for _, path := range service.pendingPaths {
		if repository, err := service.services.Repositories.Add(ctx, path); err == nil {
			identifiers = append(identifiers, repository.ID)
		}
	}
	service.pendingPaths = nil
	return identifiers
}

// CommitTemplate returns the commit template of a repository.
func (service *ApplicationService) CommitTemplate(ctx context.Context, repositoryID string) string {
	return service.services.WorkingCopy.Template(ctx, repositoryID, service.services.paths.CommitTemplateFile())
}

// OpenTerminal opens the system terminal at a repository.
func (service *ApplicationService) OpenTerminal(repositoryID string) error {
	repository, err := service.services.Repositories.Find(repositoryID)
	if err != nil {
		return err
	}
	return service.services.Editors.OpenTerminal(repository.Path, service.services.settingsStore.Get("tools.terminal"))
}

// Quit quits the application.
func (service *ApplicationService) Quit() {
	if service.services.instance != nil {
		service.services.instance.Quit()
	}
}

// eventTypes registers the event payloads for the binding generator.
func init() {
	application.RegisterEvent[domain.RepositoryChangedEvent](domain.EventRepositoryChanged)
	application.RegisterEvent[domain.RepositoryListChangedEvent](domain.EventRepositoryListChanged)
	application.RegisterEvent[domain.OperationStartedEvent](domain.EventOperationStarted)
	application.RegisterEvent[domain.OperationProgressEvent](domain.EventOperationProgress)
	application.RegisterEvent[domain.OperationOutputEvent](domain.EventOperationOutput)
	application.RegisterEvent[domain.OperationFinishedEvent](domain.EventOperationFinished)
	application.RegisterEvent[domain.SequenceChangedEvent](domain.EventSequenceChanged)
	application.RegisterEvent[domain.PromptRequestedEvent](domain.EventPromptRequested)
	application.RegisterEvent[domain.PromptClosedEvent](domain.EventPromptClosed)
	application.RegisterEvent[domain.FetchFinishedEvent](domain.EventFetchFinished)
	application.RegisterEvent[domain.ThemesChangedEvent](domain.EventThemesChanged)
	application.RegisterEvent[openRepositoryEvent](eventOpenRepository)
	application.RegisterEvent[struct{}](eventWindowFocused)
}
