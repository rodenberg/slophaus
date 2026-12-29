package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slophaus/src/features/blame"
	"slophaus/src/features/commitmessage"
	"slophaus/src/features/conflicts"
	"slophaus/src/features/customactions"
	"slophaus/src/features/diffs"
	"slophaus/src/features/editors"
	"slophaus/src/features/gitflow"
	"slophaus/src/features/history"
	"slophaus/src/features/integration"
	"slophaus/src/features/operations"
	"slophaus/src/features/patches"
	"slophaus/src/features/prompts"
	"slophaus/src/features/references"
	"slophaus/src/features/remotes"
	"slophaus/src/features/repositories"
	"slophaus/src/features/safety"
	"slophaus/src/features/secretscan"
	"slophaus/src/features/settings"
	"slophaus/src/features/stashes"
	"slophaus/src/features/synchronization"
	"slophaus/src/features/tabs"
	"slophaus/src/features/themes"
	"slophaus/src/features/windowing"
	"slophaus/src/features/workingcopy"
	"slophaus/src/features/worktrees"
	"slophaus/src/shared/applicationpaths"
	"slophaus/src/shared/database"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/secrets"
)

// services holds the feature services bound to the frontend and the
// components they share. Dependencies are wired here so features never
// construct each other.
type services struct {
	shutdownOnce sync.Once
	paths        applicationpaths.Paths
	database     *sql.DB
	bus          *eventbus.Bus
	instance     *application.App
	mainWindow   *application.WebviewWindow

	settingsStore *settings.Store
	queue         *operations.Queue
	broker        *prompts.Broker
	watcher       *diffs.ChangeWatcher

	Repositories    *repositories.Service
	Tabs            *tabs.Service
	Settings        *settings.Service
	Operations      *operations.Service
	Prompts         *prompts.Service
	References      *references.Service
	History         *history.Service
	WorkingCopy     *workingcopy.Service
	Diffs           *diffs.Service
	Synchronization *synchronization.Service
	Integration     *integration.Service
	Conflicts       *conflicts.Service
	Stashes         *stashes.Service
	Safety          *safety.Service
	Remotes         *remotes.Service
	GitFlow         *gitflow.Service
	Blame           *blame.Service
	Worktrees       *worktrees.Service
	Patches         *patches.Service
	CustomActions   *customactions.Service
	SecretScan      *secretscan.Service
	CommitMessages  *commitmessage.Service
	Editors         *editors.Service
	Themes          *themes.Service
	Dialogs         *windowing.Dialogs
	Application     *ApplicationService
}

// repositoryLocator finds repository folders for the features.
type repositoryLocator struct {
	store *repositories.Store
}

func (locator repositoryLocator) Locate(repositoryID string) (string, bool, error) {
	repository, err := locator.store.Find(repositoryID)
	if err != nil {
		return "", false, err
	}
	return repository.Path, repository.Trusted, nil
}

// queueConfiguration gives the operations queue its settings and the
// prompt environment.
type queueConfiguration struct {
	settings *settings.Store
	broker   *prompts.Broker
}

func (configuration queueConfiguration) NetworkTimeout() time.Duration {
	return configuration.settings.NetworkTimeout()
}

func (configuration queueConfiguration) PromptEnvironment() []string {
	return configuration.broker.Environment()
}

func newServices() (*services, error) {
	paths, err := applicationpaths.Resolve()
	if err != nil {
		return nil, err
	}
	connection, err := database.Open(paths.DatabaseFile())
	if err != nil {
		return nil, err
	}
	bus := eventbus.New()
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locating the Slophaus binary: %w", err)
	}

	repositoryStore := repositories.NewStore(connection)
	locator := repositoryLocator{store: repositoryStore}
	settingsStore := settings.NewStore(connection, locator)
	settingsStore.ApplyExecutable()
	broker := prompts.NewBroker(bus)
	queue := operations.NewQueue(operations.NewStore(connection), locator, queueConfiguration{settings: settingsStore, broker: broker}, bus)
	safetyService := safety.NewService(connection, queue, settingsStore)
	tabsService := tabs.NewService(connection)
	watcher := diffs.NewChangeWatcher(bus, func() time.Duration {
		return time.Duration(settingsStore.Int("", "watching.intervalMilliseconds")) * time.Millisecond
	})

	created := &services{
		paths:         paths,
		database:      connection,
		bus:           bus,
		settingsStore: settingsStore,
		queue:         queue,
		broker:        broker,
		watcher:       watcher,

		Repositories:    repositories.NewService(repositoryStore, bus, broker.Environment),
		Tabs:            tabsService,
		Settings:        settings.NewService(settingsStore),
		Operations:      operations.NewService(queue),
		Prompts:         prompts.NewService(broker),
		References:      references.NewService(queue, settingsStore, safetyService),
		History:         history.NewService(queue, settingsStore),
		WorkingCopy:     workingcopy.NewService(queue, settingsStore, safetyService, connection),
		Diffs:           diffs.NewService(queue, settingsStore, watcher),
		Synchronization: synchronization.NewService(queue, settingsStore, bus, tabsService.OpenRepositoryIDs),
		Integration:     integration.NewService(queue, safetyService, executable),
		Conflicts:       conflicts.NewService(queue),
		Stashes:         stashes.NewService(queue, safetyService),
		Safety:          safetyService,
		Remotes:         remotes.NewService(queue),
		GitFlow:         gitflow.NewService(queue),
		Blame:           blame.NewService(queue),
		Worktrees:       worktrees.NewService(queue, settingsStore),
		Patches:         patches.NewService(queue),
		CustomActions:   customactions.NewService(paths.CustomActionsFile(), connection, locator),
		SecretScan:      secretscan.NewService(queue),
		CommitMessages: commitmessage.NewService(queue, settingsStore, secrets.NewStore(paths.Root), secretscan.Redact, func(path string) bool {
			_, sensitive := secretscan.MatchFile(path)
			return sensitive
		}),
		Editors: editors.NewService(),
		Themes:  themes.NewService(themes.NewRegistry(paths.ThemesDirectory(), bus)),
	}
	created.Dialogs = windowing.NewDialogs(func() *application.App { return created.instance })
	created.Application = &ApplicationService{services: created}
	return created, nil
}

// start runs the background components once Wails runs.
func (services *services) start(ctx context.Context) error {
	if err := services.broker.Listen(services.paths.HelperDirectory()); err != nil {
		return fmt.Errorf("opening the helper channel: %w", err)
	}
	services.Safety.Expire(ctx)
	services.Synchronization.Start()
	return nil
}

// shutdown stops the background components and closes the database.
func (services *services) shutdown() {
	services.shutdownOnce.Do(func() {
		services.Synchronization.Stop()
		services.watcher.Stop()
		services.History.Close()
		services.broker.Close()
		_ = services.database.Close()
	})
}

// boundServices lists the services the frontend can call.
func (services *services) boundServices() []application.Service {
	return []application.Service{
		application.NewService(&lifecycle{services: services}),
		application.NewService(services.Repositories),
		application.NewService(services.Tabs),
		application.NewService(services.Settings),
		application.NewService(services.Operations),
		application.NewService(services.Prompts),
		application.NewService(services.References),
		application.NewService(services.History),
		application.NewService(services.WorkingCopy),
		application.NewService(services.Diffs),
		application.NewService(services.Synchronization),
		application.NewService(services.Integration),
		application.NewService(services.Conflicts),
		application.NewService(services.Stashes),
		application.NewService(services.Safety),
		application.NewService(services.Remotes),
		application.NewService(services.GitFlow),
		application.NewService(services.Blame),
		application.NewService(services.Worktrees),
		application.NewService(services.Patches),
		application.NewService(services.CustomActions),
		application.NewService(services.SecretScan),
		application.NewService(services.CommitMessages),
		application.NewService(services.Editors),
		application.NewService(services.Themes),
		application.NewService(services.Dialogs),
		application.NewService(services.Application),
	}
}
