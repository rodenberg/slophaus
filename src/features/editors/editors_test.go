package editors

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fakeService(t *testing.T, operatingSystem string, bundles []string, commands map[string]string) (*Service, *[]string) {
	t.Helper()
	applications := t.TempDir()
	for _, bundle := range bundles {
		if err := os.MkdirAll(filepath.Join(applications, bundle), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var ran []string
	return &Service{
		applicationDirectories: []string{applications},
		operatingSystem:        operatingSystem,
		find: func(name string) (string, error) {
			if path, found := commands[name]; found {
				return path, nil
			}
			return "", errors.New("missing")
		},
		run: func(name string, arguments ...string) error {
			ran = append(ran, filepath.Base(name)+" "+strings.Join(arguments, " "))
			return nil
		},
	}, &ran
}

func TestAvailableFindsBundlesOnMacOSAndCommandsElsewhere(t *testing.T) {
	service, _ := fakeService(t, "darwin", []string{"Visual Studio Code.app", "IntelliJ IDEA Ultimate.app"}, map[string]string{"zed": "/usr/local/bin/zed"})
	expected := []Editor{{"vscode", "VS Code"}, {"zed", "Zed"}, {"intellij", "IntelliJ IDEA"}}
	if editors := service.Available(); !reflect.DeepEqual(editors, expected) {
		t.Fatalf("Available() = %+v, want %+v", editors, expected)
	}

	linux, _ := fakeService(t, "linux", []string{"Visual Studio Code.app"}, map[string]string{"code": "/usr/bin/code"})
	if editors := linux.Available(); len(editors) != 1 || editors[0].Identifier != "vscode" {
		t.Fatalf("Available() on Linux = %+v", editors)
	}
}

func TestOpenUsesTheBundleOrTheCommand(t *testing.T) {
	folder := t.TempDir()
	service, ran := fakeService(t, "darwin", []string{"IntelliJ IDEA CE.app"}, map[string]string{"code": "/usr/bin/code"})
	if err := service.Open("intellij", folder); err != nil {
		t.Fatal(err)
	}
	if err := service.Open("vscode", folder); err != nil {
		t.Fatal(err)
	}
	if len(*ran) != 2 || !strings.HasPrefix((*ran)[0], "open -a ") || !strings.Contains((*ran)[0], "IntelliJ IDEA CE.app") || (*ran)[1] != "code "+folder {
		t.Fatalf("ran = %q", *ran)
	}
	if err := service.Open("cursor", folder); err == nil {
		t.Fatal("opening a missing editor succeeded")
	}
}

func TestRevealGivesExplorerAPathWithBackslashes(t *testing.T) {
	folder := filepath.ToSlash(t.TempDir())
	service, ran := fakeService(t, "windows", nil, nil)
	if err := service.Reveal(folder); err != nil {
		t.Fatal(err)
	}
	if expected := "explorer " + strings.ReplaceAll(folder, "/", `\`); len(*ran) != 1 || (*ran)[0] != expected {
		t.Fatalf("ran = %q, want %q", *ran, expected)
	}
}
