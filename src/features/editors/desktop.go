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
	switch service.operatingSystem {
	case "darwin":
		return service.run("open", "-R", path)
	case "windows":
		// Explorer reads the comma form only with backslashes.
		return service.run("explorer", "/select,"+strings.ReplaceAll(path, "/", `\`))
	}
	return service.Reveal(path)
}

// OpenFile opens a file with its default application.
func (service *Service) OpenFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		return failures.New(failures.KindNotFound, path+" does not exist")
	}
	switch service.operatingSystem {
	case "darwin":
		return service.run("open", path)
	case "windows":
		return service.run("rundll32", "url.dll,FileProtocolHandler", strings.ReplaceAll(path, "/", `\`))
	}
	return service.run("xdg-open", path)
}

// OpenTerminal opens the system terminal at a folder: the application
// named in the settings, else Terminal on macOS and Windows Terminal (or
// PowerShell when it is missing) on Windows.
func (service *Service) OpenTerminal(folder string, application string) error {
	if _, err := os.Stat(folder); err != nil {
		return failures.New(failures.KindNotFound, folder+" does not exist")
	}
	switch service.operatingSystem {
	case "darwin":
		if application == "" {
			application = "Terminal"
		}
		return service.run("open", "-a", application, folder)
	case "windows":
		folder = strings.ReplaceAll(folder, "/", `\`)
		if application != "" {
			return service.run(application, folder)
		}
		if terminal, err := service.find("wt"); err == nil {
			return service.run(terminal, "-d", folder)
		}
		return service.run("cmd", "/c", "start", "", "/d", folder, "powershell.exe", "-NoExit")
	}
	if application != "" {
		return service.run(application, folder)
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
	switch service.operatingSystem {
	case "darwin":
		return service.run("open", parsed.String())
	case "windows":
		return service.run("rundll32", "url.dll,FileProtocolHandler", parsed.String())
	}
	return service.run("xdg-open", parsed.String())
}
