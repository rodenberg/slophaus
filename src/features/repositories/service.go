package repositories

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gitstatus"
)

// avatarColors are the colors new repositories take in turn.
var avatarColors = []string{"#f08c3c", "#3f86e8", "#27a35a", "#8a5cf0", "#e0517a", "#14a3a8", "#c79a1c"}

const summaryParallelism = 6

// Service is the frontend facade of the repository list.
type Service struct {
	store     *Store
	publisher eventbus.Publisher
	prompts   PromptEnvironment
}

// PromptEnvironment gives the variables that let git ask for credentials
// through the window.
type PromptEnvironment func() []string

// NewService returns the repository list service.
func NewService(store *Store, publisher eventbus.Publisher, prompts PromptEnvironment) *Service {
	return &Service{store: store, publisher: publisher, prompts: prompts}
}

// List returns every repository, marking those whose folder is gone.
func (service *Service) List() ([]domain.Repository, error) {
	repositories, err := service.store.List()
	if err != nil {
		return nil, err
	}
	for index := range repositories {
		if _, err := os.Stat(repositories[index].Path); err != nil {
			repositories[index].Missing = true
		}
	}
	return repositories, nil
}

// Find returns one repository.
func (service *Service) Find(id string) (domain.Repository, error) {
	return service.store.Find(id)
}

// Groups returns the groups.
func (service *Service) Groups() ([]domain.RepositoryGroup, error) {
	return service.store.Groups()
}

// Add registers an existing repository; a folder inside a repository adds
// the repository. An already registered folder returns its entry.
func (service *Service) Add(ctx context.Context, path string) (domain.Repository, error) {
	root, err := repositoryRoot(ctx, path)
	if err != nil {
		return domain.Repository{}, err
	}
	return service.register(root, false)
}

func repositoryRoot(ctx context.Context, path string) (string, error) {
	path = expandHome(strings.TrimSpace(path))
	information, err := os.Stat(path)
	if err != nil || !information.IsDir() {
		return "", failures.New(failures.KindNotFound, path+" is not a folder")
	}
	runner := gitcommand.NewReader(path, false)
	output, err := runner.Run(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		bare, bareErr := runner.Run(ctx, "rev-parse", "--is-bare-repository")
		if bareErr == nil && strings.TrimSpace(bare) == "true" {
			return filepath.Abs(path)
		}
		return "", failures.Wrap(failures.KindNotARepository, path+" is not a Git repository", err)
	}
	return strings.TrimSpace(output), nil
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}

func (service *Service) register(root string, trusted bool) (domain.Repository, error) {
	if existing, found, err := service.store.FindByPath(root); err != nil || found {
		return existing, err
	}
	position, err := service.store.NextPosition()
	if err != nil {
		return domain.Repository{}, err
	}
	name := filepath.Base(root)
	repository := domain.Repository{
		ID:           uuid.NewString(),
		Name:         name,
		Path:         root,
		Position:     position,
		AvatarColor:  avatarColors[position%len(avatarColors)],
		AvatarLetter: avatarLetter(name),
		Trusted:      trusted,
	}
	if err := service.store.Save(repository); err != nil {
		return domain.Repository{}, err
	}
	service.listChanged()
	return repository, nil
}

func avatarLetter(name string) string {
	for _, character := range name {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			return strings.ToUpper(string(character))
		}
	}
	return "?"
}

func (service *Service) listChanged() {
	service.publisher.Publish(domain.EventRepositoryListChanged, domain.RepositoryListChangedEvent{})
}

func (service *Service) update(id string, change func(*domain.Repository)) (domain.Repository, error) {
	repository, err := service.store.Find(id)
	if err != nil {
		return domain.Repository{}, err
	}
	change(&repository)
	if err := service.store.Save(repository); err != nil {
		return domain.Repository{}, err
	}
	service.listChanged()
	return repository, nil
}

// Rename changes the label, never the folder.
func (service *Service) Rename(id string, name string) (domain.Repository, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.Repository{}, failures.New(failures.KindInvalidInput, "the name must not be empty")
	}
	return service.update(id, func(repository *domain.Repository) { repository.Name = name })
}

// SetGroup moves a repository into a group, or out of every group.
func (service *Service) SetGroup(id string, groupID string) (domain.Repository, error) {
	return service.update(id, func(repository *domain.Repository) { repository.GroupID = groupID })
}

// SetAvatar changes the avatar color and letter.
func (service *Service) SetAvatar(id string, color string, letter string) (domain.Repository, error) {
	return service.update(id, func(repository *domain.Repository) {
		repository.AvatarColor = color
		if letter = strings.TrimSpace(letter); letter != "" {
			repository.AvatarLetter = strings.ToUpper(string([]rune(letter)[0]))
		}
	})
}

// SetPinned pins or unpins a repository.
func (service *Service) SetPinned(id string, pinned bool) (domain.Repository, error) {
	return service.update(id, func(repository *domain.Repository) { repository.Pinned = pinned })
}

// SetHidden hides or shows a repository in the list.
func (service *Service) SetHidden(id string, hidden bool) (domain.Repository, error) {
	return service.update(id, func(repository *domain.Repository) { repository.Hidden = hidden })
}

// Trust marks a repository as trusted: its configuration may run programs
// during reads (section 15).
func (service *Service) Trust(id string, trusted bool) (domain.Repository, error) {
	return service.update(id, func(repository *domain.Repository) { repository.Trusted = trusted })
}

// MarkOpened records that a repository was opened now.
func (service *Service) MarkOpened(id string) error {
	_, err := service.update(id, func(repository *domain.Repository) { repository.LastOpenedAt = time.Now() })
	return err
}

// Locate points a repository whose folder moved at its new place.
func (service *Service) Locate(ctx context.Context, id string, path string) (domain.Repository, error) {
	root, err := repositoryRoot(ctx, path)
	if err != nil {
		return domain.Repository{}, err
	}
	return service.update(id, func(repository *domain.Repository) { repository.Path = root })
}

// Remove takes a repository off the list. Its files are never touched.
func (service *Service) Remove(id string) error {
	if err := service.store.Delete(id); err != nil {
		return err
	}
	service.listChanged()
	return nil
}

// Reorder sets the order of repositories and groups.
func (service *Service) Reorder(identifiers []string) error {
	if err := service.store.Reorder(identifiers); err != nil {
		return err
	}
	service.listChanged()
	return nil
}

// CreateGroup adds an empty group at the end.
func (service *Service) CreateGroup(name string) (domain.RepositoryGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.RepositoryGroup{}, failures.New(failures.KindInvalidInput, "the group name must not be empty")
	}
	position, err := service.store.NextPosition()
	if err != nil {
		return domain.RepositoryGroup{}, err
	}
	group := domain.RepositoryGroup{ID: uuid.NewString(), Name: name, Position: position}
	if err := service.store.SaveGroup(group); err != nil {
		return domain.RepositoryGroup{}, err
	}
	service.listChanged()
	return group, nil
}

// UpdateGroup renames, recolors or pins a group.
func (service *Service) UpdateGroup(group domain.RepositoryGroup) error {
	if strings.TrimSpace(group.Name) == "" {
		return failures.New(failures.KindInvalidInput, "the group name must not be empty")
	}
	if err := service.store.SaveGroup(group); err != nil {
		return err
	}
	service.listChanged()
	return nil
}

// DeleteGroup removes a group; its repositories stay in the list.
func (service *Service) DeleteGroup(id string) error {
	if err := service.store.DeleteGroup(id); err != nil {
		return err
	}
	service.listChanged()
	return nil
}

// Summaries returns branch, ahead and behind, changes and any unfinished
// operation for each repository, read without taking locks.
func (service *Service) Summaries(ctx context.Context, identifiers []string) []domain.RepositorySummary {
	summaries := make([]domain.RepositorySummary, len(identifiers))
	limiter := make(chan struct{}, summaryParallelism)
	var waiting sync.WaitGroup
	for index, id := range identifiers {
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			limiter <- struct{}{}
			defer func() { <-limiter }()
			summaries[index] = service.summary(ctx, id)
		}()
	}
	waiting.Wait()
	return summaries
}

func (service *Service) summary(ctx context.Context, id string) domain.RepositorySummary {
	summary := domain.RepositorySummary{RepositoryID: id}
	repository, err := service.store.Find(id)
	if err != nil {
		summary.Missing = true
		return summary
	}
	if _, err := os.Stat(repository.Path); err != nil {
		summary.Missing = true
		return summary
	}
	runner := gitcommand.NewReader(repository.Path, repository.Trusted)
	output, err := runner.Run(ctx, gitstatus.Arguments...)
	if err != nil {
		return summary
	}
	status := gitstatus.Parse(output)
	summary.Branch = status.Branch
	summary.Detached = status.Detached
	summary.Ahead = status.Ahead
	summary.Behind = status.Behind
	summary.Changes = status.ChangeCount
	summary.Conflicts = status.Conflicts
	if kind := sequenceKind(ctx, runner); kind != "" {
		summary.Sequence = &kind
	}
	return summary
}

// sequenceKind tells which unfinished operation the files git leaves show.
func sequenceKind(ctx context.Context, runner *gitcommand.Runner) domain.SequenceKind {
	output, err := runner.Run(ctx, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return ""
	}
	gitDirectory := strings.TrimSpace(output)
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(gitDirectory, name))
		return err == nil
	}
	switch {
	case exists("rebase-merge"), exists("rebase-apply/rebasing"):
		return domain.SequenceRebase
	case exists("rebase-apply"):
		return domain.SequenceApplyMailbox
	case exists("MERGE_HEAD"):
		return domain.SequenceMerge
	case exists("CHERRY_PICK_HEAD"):
		return domain.SequenceCherryPick
	case exists("REVERT_HEAD"):
		return domain.SequenceRevert
	case exists("BISECT_LOG"):
		return domain.SequenceBisect
	}
	return ""
}
