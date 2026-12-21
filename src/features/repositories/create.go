package repositories

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

const (
	scanDepth          = 4
	folderMode         = 0o755
	fileMode           = 0o644
	defaultBranchName  = "main"
	firstCommitMessage = "Initial commit"
)

// skippedFolders are never scanned: they are large and hold no repositories
// of the user's own.
var skippedFolders = map[string]bool{"node_modules": true, "vendor": true, "Library": true, ".Trash": true, "target": true, "build": true, "dist": true}

// ignoreTemplates are the .gitignore files a new repository can start with.
var ignoreTemplates = map[string]string{
	"macOS":  ".DS_Store\n.AppleDouble\n.LSOverride\n._*\n",
	"Go":     "*.exe\n*.test\n*.out\nvendor/\ngo.work\n",
	"Node":   "node_modules/\nnpm-debug.log*\ndist/\n.env\n",
	"Python": "__pycache__/\n*.py[cod]\n.venv/\nvenv/\n.env\ndist/\nbuild/\n*.egg-info/\n",
	"Java":   "*.class\n*.jar\ntarget/\nbuild/\n.gradle/\n",
	"Swift":  ".build/\nxcuserdata/\nDerivedData/\n*.xcodeproj/project.xcworkspace/\n",
	"Rust":   "target/\nCargo.lock\n",
}

// IgnoreTemplates lists the .gitignore templates offered by Create.
func (service *Service) IgnoreTemplates() []string {
	names := make([]string, 0, len(ignoreTemplates))
	for name := range ignoreTemplates {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// CreateOptions describes a new repository.
type CreateOptions struct {
	Path           string   `json:"path"`
	DefaultBranch  string   `json:"defaultBranch"`
	FirstCommit    bool     `json:"firstCommit"`
	IgnoreTemplate []string `json:"ignoreTemplate"`
}

// Create runs `git init` in a folder (made if missing), with an optional
// .gitignore and first commit, and adds it to the list.
func (service *Service) Create(ctx context.Context, options CreateOptions) (domain.Repository, error) {
	path := expandHome(strings.TrimSpace(options.Path))
	if path == "" {
		return domain.Repository{}, failures.New(failures.KindInvalidInput, "choose a folder")
	}
	if err := os.MkdirAll(path, folderMode); err != nil {
		return domain.Repository{}, failures.Wrap(failures.KindInvalidInput, "could not create "+path, err)
	}
	branch := strings.TrimSpace(options.DefaultBranch)
	if branch == "" {
		branch = defaultBranchName
	}
	runner := gitcommand.NewRunner(path)
	if _, err := runner.Run(ctx, "init", "--initial-branch="+branch); err != nil {
		return domain.Repository{}, gitFailure("could not create the repository", err)
	}
	var ignored []string
	for _, name := range options.IgnoreTemplate {
		if template, known := ignoreTemplates[name]; known {
			ignored = append(ignored, "# "+name+"\n"+template)
		}
	}
	if len(ignored) > 0 {
		if err := os.WriteFile(filepath.Join(path, ".gitignore"), []byte(strings.Join(ignored, "\n")), fileMode); err != nil {
			return domain.Repository{}, err
		}
	}
	if options.FirstCommit {
		if len(ignored) > 0 {
			if _, err := runner.Run(ctx, "add", ".gitignore"); err != nil {
				return domain.Repository{}, gitFailure("could not stage .gitignore", err)
			}
		}
		if _, err := runner.Run(ctx, "commit", "--allow-empty", "--message", firstCommitMessage); err != nil {
			return domain.Repository{}, gitFailure("could not make the first commit", err)
		}
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		root = path
	}
	return service.register(root, true)
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}

// Scan finds every repository under a folder, to a depth of four.
func (service *Service) Scan(folder string) ([]domain.ScannedRepository, error) {
	root := expandHome(strings.TrimSpace(folder))
	if information, err := os.Stat(root); err != nil || !information.IsDir() {
		return nil, failures.New(failures.KindNotFound, root+" is not a folder")
	}
	found := []domain.ScannedRepository{}
	rootDepth := strings.Count(filepath.Clean(root), string(filepath.Separator))
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		if strings.Count(path, string(filepath.Separator))-rootDepth > scanDepth || skippedFolders[entry.Name()] {
			return fs.SkipDir
		}
		if strings.HasPrefix(entry.Name(), ".") && path != root {
			return fs.SkipDir
		}
		if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
			_, registered, _ := service.store.FindByPath(path)
			found = append(found, domain.ScannedRepository{Path: path, Name: filepath.Base(path), Registered: registered})
			return fs.SkipDir
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return nil, err
	}
	return found, nil
}

// AddMany registers several scanned repositories at once.
func (service *Service) AddMany(ctx context.Context, paths []string) ([]domain.Repository, error) {
	added := []domain.Repository{}
	for _, path := range paths {
		repository, err := service.Add(ctx, path)
		if err != nil {
			return added, err
		}
		added = append(added, repository)
	}
	return added, nil
}
