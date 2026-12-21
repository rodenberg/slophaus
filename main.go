package main

import (
	"embed"
	"log"
	"os"

	"slophaus/src/app"
)

// The frontend build output is embedded into the binary so the application
// runs as a single executable.
//
//go:embed all:frontend/dist
var frontendAssets embed.FS

func main() {
	// Git runs this binary as its askpass program and as the editors of an
	// interactive rebase; those runs never open a window.
	if code, helped := app.RunHelper(os.Args); helped {
		os.Exit(code)
	}
	if err := app.Run(frontendAssets, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
