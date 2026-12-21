// Package editors finds the editors and IDEs installed on the computer and
// opens a folder in one of them.
package editors

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"slophaus/src/shared/executablelookup"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/process"
)

// Editor is an editor or IDE that can open a folder.
type Editor struct {
	Identifier string `json:"identifier"`
	Name       string `json:"name"`
}

// candidate is an editor Slophaus knows: the bundles it ships as on macOS,
// as glob patterns, and its command elsewhere.
type candidate struct {
	identifier string
	name       string
	bundles    []string
	command    string
}

// candidates are listed in the order the menu shows them.
var candidates = []candidate{
	{"vscode", "VS Code", []string{"Visual Studio Code.app"}, "code"},
	{"cursor", "Cursor", []string{"Cursor.app"}, "cursor"},
	{"windsurf", "Windsurf", []string{"Windsurf.app"}, "windsurf"},
	{"zed", "Zed", []string{"Zed.app"}, "zed"},
	{"intellij", "IntelliJ IDEA", []string{"IntelliJ IDEA*.app"}, "idea"},
	{"webstorm", "WebStorm", []string{"WebStorm*.app"}, "webstorm"},
	{"goland", "GoLand", []string{"GoLand*.app"}, "goland"},
	{"pycharm", "PyCharm", []string{"PyCharm*.app"}, "pycharm"},
	{"rider", "Rider", []string{"Rider*.app"}, "rider"},
	{"fleet", "Fleet", []string{"Fleet.app"}, "fleet"},
	{"sublime", "Sublime Text", []string{"Sublime Text.app"}, "subl"},
	{"xcode", "Xcode", []string{"Xcode.app"}, ""},
}

// Service lists the installed editors and opens folders in them.
type Service struct {
	// applicationDirectories are searched for macOS bundles.
	applicationDirectories []string
	operatingSystem        string
	find                   func(name string) (string, error)
	run                    func(name string, arguments ...string) error
}

// NewService returns the editors service of this computer.
func NewService() *Service {
	home, _ := os.UserHomeDir()
	return &Service{
		applicationDirectories: []string{
			"/Applications",
			filepath.Join(home, "Applications"),
			// JetBrains Toolbox installs its IDEs there.
			filepath.Join(home, "Applications", "JetBrains Toolbox"),
		},
		operatingSystem: runtime.GOOS,
		find:            executablelookup.Find,
		run:             start,
	}
}

// Available returns the editors installed on the computer.
func (service *Service) Available() []Editor {
	editors := []Editor{}
	for _, candidate := range candidates {
		if service.launcher(candidate) != nil {
			editors = append(editors, Editor{Identifier: candidate.identifier, Name: candidate.name})
		}
	}
	return editors
}

// Open opens a folder in an editor.
func (service *Service) Open(identifier string, folder string) error {
	if _, err := os.Stat(folder); err != nil {
		return failures.New(failures.KindNotFound, folder+" does not exist")
	}
	for _, candidate := range candidates {
		if candidate.identifier != identifier {
			continue
		}
		launch := service.launcher(candidate)
		if launch == nil {
			return failures.New(failures.KindExecutableMissing, candidate.name+" is not installed")
		}
		return launch(folder)
	}
	return failures.New(failures.KindInvalidInput, "unknown editor "+identifier)
}

// Reveal shows a folder in the file manager.
func (service *Service) Reveal(folder string) error {
	if _, err := os.Stat(folder); err != nil {
		return failures.New(failures.KindNotFound, folder+" does not exist")
	}
	switch service.operatingSystem {
	case "darwin":
		return service.run("open", folder)
	case "windows":
		// Explorer opens the Documents folder when the path has slashes, as
		// the paths git gives do.
		return service.run("explorer", strings.ReplaceAll(folder, "/", `\`))
	default:
		return service.run("xdg-open", folder)
	}
}

// launcher returns how to open a folder in an editor, or nil when it is not
// installed. A macOS bundle is preferred to a command, which may be missing.
func (service *Service) launcher(candidate candidate) func(folder string) error {
	if service.operatingSystem == "darwin" {
		if bundle := service.bundle(candidate); bundle != "" {
			return func(folder string) error { return service.run("open", "-a", bundle, folder) }
		}
	}
	if candidate.command == "" {
		return nil
	}
	path, err := service.find(candidate.command)
	if err != nil {
		return nil
	}
	return func(folder string) error { return service.run(path, folder) }
}

// bundle finds the newest-named macOS bundle of an editor.
func (service *Service) bundle(candidate candidate) string {
	var found []string
	for _, directory := range service.applicationDirectories {
		for _, pattern := range candidate.bundles {
			matches, _ := filepath.Glob(filepath.Join(directory, pattern))
			found = append(found, matches...)
		}
	}
	if len(found) == 0 {
		return ""
	}
	sort.Strings(found)
	return found[len(found)-1]
}

// start runs a command without waiting for the editor to quit.
func start(name string, arguments ...string) error {
	command := exec.Command(name, arguments...)
	process.HideConsoleOnly(command)
	if err := command.Start(); err != nil {
		return failures.Wrap(failures.KindExecutableMissing, "could not start "+filepath.Base(name), err)
	}
	go func() { _ = command.Wait() }()
	return nil
}
