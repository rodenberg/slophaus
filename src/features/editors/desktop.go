package editors

import (
	"net/url"
	"os"
	"strings"

	"slophaus/src/shared/failures"
)

// RevealFile selects a file in the file manager.
func (service *Service) RevealFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		return failures.New(failures.KindNotFound, path+" does not exist")
	}
	if service.operatingSystem == "darwin" {
		return service.run("open", "-R", path)
	}
	return service.Reveal(path)
}

// OpenFile opens a file with its default application.
func (service *Service) OpenFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		return failures.New(failures.KindNotFound, path+" does not exist")
	}
	if service.operatingSystem == "darwin" {
		return service.run("open", path)
	}
	return service.run("xdg-open", path)
}

// OpenTerminal opens the system terminal at a folder: the application
// named in the settings, else Terminal.
func (service *Service) OpenTerminal(folder string, application string) error {
	if _, err := os.Stat(folder); err != nil {
		return failures.New(failures.KindNotFound, folder+" does not exist")
	}
	if application == "" {
		application = "Terminal"
	}
	if service.operatingSystem == "darwin" {
		return service.run("open", "-a", application, folder)
	}
	return service.run("x-terminal-emulator", "--working-directory", folder)
}

// OpenAddress opens a web address in the browser. Only http and https are
// allowed.
func (service *Service) OpenAddress(address string) error {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return failures.New(failures.KindInvalidInput, "only web addresses can be opened")
	}
	if service.operatingSystem == "darwin" {
		return service.run("open", parsed.String())
	}
	return service.run("xdg-open", parsed.String())
}
