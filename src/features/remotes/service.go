// Package remotes lists, adds, edits, renames and removes the remotes of a
// repository, tests their addresses and switches them between HTTPS and SSH
// (F-REMOTE).
package remotes

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

const testTimeout = 20 * time.Second

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
	Submit(ctx context.Context, request domain.OperationRequest, preview bool) (domain.Outcome, error)
}

// Service is the frontend facade of remotes.
type Service struct {
	git Git
}

// NewService returns the remotes service.
func NewService(git Git) *Service {
	return &Service{git: git}
}

var (
	scpPattern = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)
	urlPattern = regexp.MustCompile(`^[a-z+]+://(?:[^@/]+@)?([^/:]+)(?::\d+)?/(.+)$`)
)

// ParseAddress reads host, owner and project from a remote address such as
// git@github.com:owner/project.git or https://gitlab.com/group/sub/project.
func ParseAddress(address string) (host string, owner string, project string) {
	address = strings.TrimSpace(address)
	var path string
	if match := urlPattern.FindStringSubmatch(address); match != nil {
		host, path = match[1], match[2]
	} else if match := scpPattern.FindStringSubmatch(address); match != nil && !strings.HasPrefix(address, "/") {
		host, path = match[1], match[2]
	} else {
		return "", "", ""
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if index := strings.LastIndex(path, "/"); index >= 0 {
		return host, path[:index], path[index+1:]
	}
	return host, "", path
}

// WebAddress returns the page of a repository on its hosting site.
func WebAddress(address string) string {
	host, owner, project := ParseAddress(address)
	if host == "" || project == "" {
		return ""
	}
	if host == "ssh.dev.azure.com" || strings.HasSuffix(host, "vs-ssh.visualstudio.com") {
		parts := strings.Split(owner, "/")
		if len(parts) >= 2 {
			return "https://dev.azure.com/" + parts[len(parts)-2] + "/" + parts[len(parts)-1] + "/_git/" + project
		}
	}
	if owner == "" {
		return "https://" + host + "/" + project
	}
	return "https://" + host + "/" + owner + "/" + project
}

// SwitchProtocol turns an HTTPS address into its SSH form and back.
func SwitchProtocol(address string) string {
	host, owner, project := ParseAddress(address)
	if host == "" {
		return address
	}
	path := project
	if owner != "" {
		path = owner + "/" + project
	}
	if strings.HasPrefix(address, "http") {
		return "git@" + host + ":" + path + ".git"
	}
	return "https://" + host + "/" + path + ".git"
}

// List returns the remotes with their addresses.
func (service *Service) List(ctx context.Context, repositoryID string) ([]domain.Remote, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	output, err := runner.Run(ctx, "remote", "--verbose")
	if err != nil {
		return nil, failures.Wrap(failures.KindGitFailed, "could not list the remotes", err)
	}
	byName := map[string]*domain.Remote{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		remote, found := byName[fields[0]]
		if !found {
			remote = &domain.Remote{Name: fields[0]}
			byName[fields[0]] = remote
		}
		if fields[2] == "(fetch)" {
			remote.FetchURL = fields[1]
		} else {
			remote.PushURL = fields[1]
		}
	}
	remotes := []domain.Remote{}
	for _, remote := range byName {
		remote.Host, remote.Owner, remote.Project = ParseAddress(remote.FetchURL)
		remote.WebURL = WebAddress(remote.FetchURL)
		remotes = append(remotes, *remote)
	}
	sort.Slice(remotes, func(first, second int) bool {
		if remotes[first].Name == "origin" || remotes[second].Name == "origin" {
			return remotes[first].Name == "origin"
		}
		return remotes[first].Name < remotes[second].Name
	})
	return remotes, nil
}

func (service *Service) submit(ctx context.Context, repositoryID string, title string, commands ...domain.PlannedCommand) error {
	_, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "remote", Title: title, Commands: commands,
		Changes: []string{domain.PartConfiguration, domain.PartReferences},
	}, false)
	return err
}

// Add adds a remote, with a separate push address when given.
func (service *Service) Add(ctx context.Context, repositoryID string, remote domain.Remote, fetch bool) error {
	name := strings.TrimSpace(remote.Name)
	if name == "" || strings.TrimSpace(remote.FetchURL) == "" {
		return failures.New(failures.KindInvalidInput, "a name and an address are needed")
	}
	commands := []domain.PlannedCommand{{Arguments: []string{"remote", "add", name, strings.TrimSpace(remote.FetchURL)}}}
	if push := strings.TrimSpace(remote.PushURL); push != "" && push != remote.FetchURL {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"remote", "set-url", "--push", name, push}})
	}
	if fetch {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"fetch", "--progress", name}, Network: true})
	}
	return service.submit(ctx, repositoryID, "Add remote "+name, commands...)
}

// Update changes the fetch and push addresses of a remote.
func (service *Service) Update(ctx context.Context, repositoryID string, name string, fetchURL string, pushURL string) error {
	commands := []domain.PlannedCommand{{Arguments: []string{"remote", "set-url", name, strings.TrimSpace(fetchURL)}}}
	pushURL = strings.TrimSpace(pushURL)
	if pushURL != "" && pushURL != strings.TrimSpace(fetchURL) {
		commands = append(commands, domain.PlannedCommand{Arguments: []string{"remote", "set-url", "--push", name, pushURL}})
		return service.submit(ctx, repositoryID, "Change the address of "+name, commands...)
	}
	// One address for both: a separate push address, if any, goes away. Git
	// reports a missing key as an error, which is not one here.
	unset := domain.PlannedCommand{Arguments: []string{"config", "--unset-all", "remote." + name + ".pushurl"}}
	_, err := service.git.Submit(ctx, domain.OperationRequest{
		RepositoryID: repositoryID, Kind: "remote", Title: "Change the address of " + name,
		Commands: append(commands, unset), Changes: []string{domain.PartConfiguration},
		Perform: func(run func(domain.PlannedCommand) (string, error)) error {
			if _, err := run(commands[0]); err != nil {
				return err
			}
			_, _ = run(unset)
			return nil
		},
	}, false)
	return err
}

// Rename renames a remote and its remote branches.
func (service *Service) Rename(ctx context.Context, repositoryID string, oldName string, newName string) error {
	return service.submit(ctx, repositoryID, "Rename remote "+oldName, domain.PlannedCommand{Arguments: []string{"remote", "rename", oldName, newName}})
}

// Remove removes a remote and its remote branches.
func (service *Service) Remove(ctx context.Context, repositoryID string, name string) error {
	return service.submit(ctx, repositoryID, "Remove remote "+name, domain.PlannedCommand{Arguments: []string{"remote", "remove", name}, Destructive: true})
}

// Prune removes the remote branches that no longer exist on the remote.
func (service *Service) Prune(ctx context.Context, repositoryID string, name string) error {
	return service.submit(ctx, repositoryID, "Prune "+name, domain.PlannedCommand{Arguments: []string{"remote", "prune", name}, Network: true})
}

// SwitchProtocol moves a remote between HTTPS and SSH.
func (service *Service) Switch(ctx context.Context, repositoryID string, name string) error {
	remotes, err := service.List(ctx, repositoryID)
	if err != nil {
		return err
	}
	for _, remote := range remotes {
		if remote.Name == name {
			return service.submit(ctx, repositoryID, "Switch "+name+" between HTTPS and SSH",
				domain.PlannedCommand{Arguments: []string{"remote", "set-url", name, SwitchProtocol(remote.FetchURL)}})
		}
	}
	return failures.New(failures.KindNotFound, "no remote named "+name)
}

// Test checks that an address answers, without prompting.
func (service *Service) Test(ctx context.Context, repositoryID string, address string) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	if _, err := runner.Run(ctx, "ls-remote", "--heads", "--", address); err != nil {
		if commandError, ok := gitcommand.AsCommandError(err); ok && commandError.Reason() != "" {
			return "", failures.New(failures.KindHostUnreachable, commandError.Reason())
		}
		return "", failures.New(failures.KindHostUnreachable, "the address did not answer")
	}
	return "The address answers.", nil
}
