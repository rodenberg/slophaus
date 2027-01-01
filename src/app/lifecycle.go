package app

import (
	"context"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slophaus/src/features/integration"
	"slophaus/src/features/prompts"
	"slophaus/src/shared/executablelookup"
	"slophaus/src/shared/helperchannel"
)

// lifecycle starts the background components once Wails runs and stops them
// when it quits. It exposes no method to the frontend.
type lifecycle struct {
	services *services
}

// ServiceStartup is called by Wails when the application starts.
func (component *lifecycle) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	// The login shell may take seconds; Run already applied the usual folders.
	go func() {
		executablelookup.LoadLoginShellPath(ctx)
		_ = executablelookup.ApplySearchPath()
	}()
	return component.services.start(ctx)
}

// ServiceShutdown is called by Wails when the application quits.
func (component *lifecycle) ServiceShutdown() error {
	component.services.shutdown()
	return nil
}

// RunHelper runs the binary as one of git's helpers when it was started as
// one, and reports whether it did. Helpers never open a window.
func RunHelper(arguments []string) (int, bool) {
	if len(arguments) > 1 && integration.IsEditorRole(arguments[1]) {
		return integration.RunEditor(arguments[1], arguments[2:]), true
	}
	if os.Getenv(helperchannel.HelperVariable) == prompts.HelperAskpass {
		return prompts.RunAskpass(arguments[1:]), true
	}
	return 0, false
}
