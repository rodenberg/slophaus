// Package history reads the commit history in two steps, topology first and
// rows for what is on screen, plus commit details, search and file history
// (F-HIST, F-SEARCH, section 10.4).
package history

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"slophaus/src/domain"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitchanges"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/objectreader"
	"slophaus/src/shared/pathidentity"
)

const (
	defaultTopologyLimit = 200000
	defaultSearchLimit   = 500
	maximumRowsPerCall   = 2000
	rowCacheSize         = 20000
)

// Git is the part of the operations queue this feature uses.
type Git interface {
	Reader(repositoryID string) (*gitcommand.Runner, error)
}

// Settings gives the preferences this feature reads.
type Settings interface {
	Int(repositoryID string, key string) int
}

// Service serves the History, Search and file history views.
type Service struct {
	git      Git
	settings Settings

	mutex   sync.Mutex
	readers map[string]*objectreader.Reader
	rows    map[string]domain.Commit
}

// NewService returns the history service.
func NewService(git Git, settings Settings) *Service {
	return &Service{git: git, settings: settings, readers: map[string]*objectreader.Reader{}, rows: map[string]domain.Commit{}}
}

// Close ends the object readers.
func (service *Service) Close() {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	for _, reader := range service.readers {
		reader.Close()
	}
	service.readers = map[string]*objectreader.Reader{}
}

func (service *Service) reader(runner *gitcommand.Runner) *objectreader.Reader {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	key := pathidentity.Key(runner.WorkingDirectory())
	reader, found := service.readers[key]
	if !found {
		reader = objectreader.New(runner)
		service.readers[key] = reader
	}
	return reader
}

// TopologyOptions is the scope and order of the graph.
type TopologyOptions struct {
	// Scope is "all" or "current".
	Scope       string   `json:"scope"`
	Remotes     bool     `json:"remotes"`
	Tags        bool     `json:"tags"`
	Order       string   `json:"order"`
	FirstParent bool     `json:"firstParent"`
	Hidden      []string `json:"hidden"`
	Limit       int      `json:"limit"`
}

// Topology returns hash and parents of every commit in scope, newest first.
func (service *Service) Topology(ctx context.Context, repositoryID string, options TopologyOptions) (domain.Topology, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.Topology{}, err
	}
	if _, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		if options.Scope != "all" {
			return domain.Topology{Nodes: []domain.GraphNode{}}, nil
		}
	}
	limit := options.Limit
	if limit <= 0 {
		limit = service.settings.Int(repositoryID, "history.topologyLimit")
	}
	if limit <= 0 {
		limit = defaultTopologyLimit
	}
	output, err := runner.Run(ctx, TopologyArguments(options, limit+1, headExists(ctx, runner))...)
	if err != nil {
		return domain.Topology{}, gitFailure("could not read the history", err)
	}
	nodes := ParseTopology(output)
	topology := domain.Topology{Nodes: nodes}
	if len(nodes) > limit {
		topology.Nodes = nodes[:limit]
		topology.Truncated = true
	}
	return topology, nil
}

func headExists(ctx context.Context, runner *gitcommand.Runner) bool {
	_, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "HEAD")
	return err == nil
}

// TopologyArguments builds the rev-list command of the options.
func TopologyArguments(options TopologyOptions, limit int, withHead bool) []string {
	arguments := []string{"rev-list", "--parents", "--max-count=" + strconv.Itoa(limit)}
	if options.Order == "topological" {
		arguments = append(arguments, "--topo-order")
	} else {
		arguments = append(arguments, "--date-order")
	}
	if options.FirstParent {
		arguments = append(arguments, "--first-parent")
	}
	if options.Scope == "all" {
		for _, hidden := range options.Hidden {
			arguments = append(arguments, "--exclude="+hidden)
		}
		arguments = append(arguments, "--branches")
		if options.Remotes {
			for _, hidden := range options.Hidden {
				arguments = append(arguments, "--exclude="+hidden)
			}
			arguments = append(arguments, "--remotes")
		}
		if options.Tags {
			arguments = append(arguments, "--tags")
		}
	}
	if withHead {
		arguments = append(arguments, "HEAD")
	}
	return append(arguments, "--")
}

// ParseTopology reads "hash parent parent" lines.
func ParseTopology(output string) []domain.GraphNode {
	nodes := make([]domain.GraphNode, 0, strings.Count(output, "\n"))
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		nodes = append(nodes, domain.GraphNode{Hash: fields[0], Parents: fields[1:]})
	}
	return nodes
}

// Commits returns the rows of the commits, read from the long-lived object
// reader and cached.
func (service *Service) Commits(repositoryID string, hashes []string) ([]domain.Commit, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	if len(hashes) > maximumRowsPerCall {
		hashes = hashes[:maximumRowsPerCall]
	}
	reader := service.reader(runner)
	commits := make([]domain.Commit, 0, len(hashes))
	for _, hash := range hashes {
		service.mutex.Lock()
		cached, found := service.rows[hash]
		service.mutex.Unlock()
		if found {
			commits = append(commits, cached)
			continue
		}
		commit, _, err := reader.ReadCommit(hash)
		if err != nil {
			continue
		}
		service.mutex.Lock()
		if len(service.rows) > rowCacheSize {
			service.rows = map[string]domain.Commit{}
		}
		service.rows[hash] = commit
		service.mutex.Unlock()
		commits = append(commits, commit)
	}
	return commits, nil
}

// Details returns everything the details pane shows for a commit.
func (service *Service) Details(ctx context.Context, repositoryID string, hash string, parent int) (domain.CommitDetails, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.CommitDetails{}, err
	}
	commit, body, err := service.reader(runner).ReadCommit(hash)
	if err != nil {
		return domain.CommitDetails{}, failures.Wrap(failures.KindNotFound, "commit "+hash+" not found", err)
	}
	details := domain.CommitDetails{Commit: commit, Body: body, Contained: []string{}}
	details.Signature = readSignature(ctx, runner, hash)
	base := gitchanges.EmptyTree
	if len(commit.Parents) > 0 {
		index := parent
		if index < 0 || index >= len(commit.Parents) {
			index = 0
		}
		base = commit.Parents[index]
	}
	files, err := gitchanges.Read(ctx, runner, base, hash)
	if err != nil {
		return domain.CommitDetails{}, gitFailure("could not list the changed files", err)
	}
	details.Files = files
	return details, nil
}

// readSignature runs the signature check of one commit.
func readSignature(ctx context.Context, runner *gitcommand.Runner, hash string) domain.Signature {
	output, err := runner.Run(ctx, "log", "-1", "--format=%G?%x00%GS%x00%GK", hash)
	if err != nil {
		return domain.Signature{State: domain.SignatureNone}
	}
	fields := strings.Split(strings.TrimRight(output, "\n"), "\x00")
	signature := domain.Signature{State: domain.SignatureNone}
	if len(fields) > 1 {
		signature.Signer = fields[1]
	}
	switch fields[0] {
	case "G", "U", "X", "Y":
		signature.State = domain.SignatureGood
	case "B", "R":
		signature.State = domain.SignatureBad
	case "E":
		signature.State = domain.SignatureUnknownKey
	}
	if len(fields) > 2 && strings.HasPrefix(fields[2], "SHA256:") {
		signature.Kind = "SSH"
	} else if signature.State != domain.SignatureNone {
		signature.Kind = "GPG"
	}
	return signature
}

// Containing lists the branches and tags that contain a commit.
func (service *Service) Containing(ctx context.Context, repositoryID string, hash string) ([]string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	output, err := runner.Run(ctx, "for-each-ref", "--contains="+hash, "--format=%(refname:short)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return nil, gitFailure("could not list what contains the commit", err)
	}
	names := []string{}
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasSuffix(line, "/HEAD") {
			names = append(names, line)
		}
	}
	return names, nil
}

// Resolve turns a hash prefix, branch or tag into a commit hash.
func (service *Service) Resolve(ctx context.Context, repositoryID string, name string) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	output, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", strings.TrimSpace(name)+"^{commit}")
	if err != nil {
		return "", failures.New(failures.KindNotFound, "nothing named "+name)
	}
	return strings.TrimSpace(output), nil
}

// Search returns the commits matching a query, newest first.
func (service *Service) Search(ctx context.Context, repositoryID string, query domain.SearchQuery) ([]domain.Commit, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(query.Text) == "" && query.Author == "" && query.Path == "" {
		return []domain.Commit{}, nil
	}
	if query.Kind == "hash" {
		hash, err := service.Resolve(ctx, repositoryID, query.Text)
		if err != nil {
			return []domain.Commit{}, nil
		}
		return service.Commits(repositoryID, []string{hash})
	}
	output, err := runner.Run(ctx, SearchArguments(query)...)
	if err != nil {
		return nil, gitFailure("the search failed", err)
	}
	return service.Commits(repositoryID, strings.Fields(output))
}

// SearchArguments builds the git log command of a query.
func SearchArguments(query domain.SearchQuery) []string {
	limit := query.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	arguments := []string{"log", "--format=%H", "--max-count=" + strconv.Itoa(limit)}
	if !query.MatchCase {
		arguments = append(arguments, "--regexp-ignore-case")
	}
	if query.RegularSyntax {
		arguments = append(arguments, "--extended-regexp")
	} else if query.Kind != "content" {
		arguments = append(arguments, "--fixed-strings")
	}
	text := strings.TrimSpace(query.Text)
	path := strings.TrimSpace(query.Path)
	switch query.Kind {
	case "author":
		if text != "" {
			arguments = append(arguments, "--author="+text)
		}
	case "content":
		if text != "" {
			if query.RegularSyntax {
				arguments = append(arguments, "-G"+text)
			} else {
				arguments = append(arguments, "-S"+text)
			}
		}
	case "file":
		if text != "" && path == "" {
			path = "*" + text + "*"
		}
	default:
		if text != "" {
			arguments = append(arguments, "--grep="+text)
		}
	}
	if query.Author != "" && query.Kind != "author" {
		arguments = append(arguments, "--author="+query.Author)
	}
	if query.Since != "" {
		arguments = append(arguments, "--since="+query.Since)
	}
	if query.Until != "" {
		arguments = append(arguments, "--until="+query.Until)
	}
	if query.AllBranches {
		arguments = append(arguments, "--branches", "--remotes", "--tags")
	}
	arguments = append(arguments, "HEAD", "--")
	if path != "" {
		// Without glob magic a * also matches across folders.
		path = strings.TrimPrefix(path, "/")
		if !strings.ContainsAny(path, "*?[") {
			path += "*"
		}
		arguments = append(arguments, ":(icase)"+path)
	}
	return arguments
}

// FileHistory returns every commit that touched a path, following renames
// for a file.
func (service *Service) FileHistory(ctx context.Context, repositoryID string, path string, fromCommit string) ([]domain.Commit, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return nil, err
	}
	if fromCommit == "" {
		fromCommit = "HEAD"
	}
	arguments := []string{"log", "--format=%H", "--max-count=" + strconv.Itoa(defaultSearchLimit)}
	if !strings.HasSuffix(path, "/") {
		arguments = append(arguments, "--follow")
	}
	output, err := runner.Run(ctx, append(arguments, fromCommit, "--", path)...)
	if err != nil {
		return nil, gitFailure("could not read the history of "+path, err)
	}
	return service.Commits(repositoryID, strings.Fields(output))
}

// FileAt returns a file's content at a commit, for "view as it was".
func (service *Service) FileAt(ctx context.Context, repositoryID string, commit string, path string) (string, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return "", err
	}
	object, err := service.reader(runner).Read(commit + ":" + path)
	if err != nil {
		return "", failures.New(failures.KindNotFound, path+" does not exist at "+shortHash(commit))
	}
	return string(object.Content), nil
}

func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}

func gitFailure(message string, err error) error {
	if commandError, ok := gitcommand.AsCommandError(err); ok {
		return failures.Wrap(failures.KindGitFailed, message+": "+commandError.Reason(), err)
	}
	return failures.Wrap(failures.KindGitFailed, message, err)
}
