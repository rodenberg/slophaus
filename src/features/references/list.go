package references

import (
	"context"
	"strconv"
	"strings"

	"slophaus/src/domain"
)

// forEachReferenceFormat prints one reference per line, fields separated by
// NUL bytes.
const forEachReferenceFormat = "%(refname)%00%(objectname)%00%(*objectname)%00%(upstream)%00%(upstream:track,nobracket)%00%(HEAD)%00%(worktreepath)%00%(objecttype)%00%(contents:subject)%00%(committerdate:unix)%00%(*committerdate:unix)"

const forEachReferenceFields = 11

// ParseReferences reads the output of for-each-ref with the format above.
func ParseReferences(output string) []domain.Reference {
	references := []domain.Reference{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != forEachReferenceFields {
			continue
		}
		fullName := fields[0]
		reference := domain.Reference{FullName: fullName, Commit: fields[1], Subject: fields[8]}
		reference.CommittedAt, _ = strconv.ParseInt(fields[9], 10, 64)
		switch {
		case strings.HasPrefix(fullName, "refs/heads/"):
			reference.Kind = domain.ReferenceKindLocal
			reference.Name = strings.TrimPrefix(fullName, "refs/heads/")
			reference.Upstream = shortRemoteName(fields[3])
			reference.Current = fields[5] == "*"
			if !reference.Current {
				reference.WorktreePath = fields[6]
			}
			readTrack(&reference, fields[4])
		case strings.HasPrefix(fullName, "refs/remotes/"):
			name := strings.TrimPrefix(fullName, "refs/remotes/")
			if strings.HasSuffix(name, "/HEAD") {
				continue
			}
			reference.Kind = domain.ReferenceKindRemote
			reference.Name = name
			reference.Remote, _, _ = strings.Cut(name, "/")
		case strings.HasPrefix(fullName, "refs/tags/"):
			reference.Kind = domain.ReferenceKindTag
			reference.Name = strings.TrimPrefix(fullName, "refs/tags/")
			reference.Annotated = fields[7] == "tag"
			if fields[2] != "" {
				reference.Commit = fields[2]
				reference.CommittedAt, _ = strconv.ParseInt(fields[10], 10, 64)
			}
		default:
			continue
		}
		references = append(references, reference)
	}
	return references
}

func shortRemoteName(upstream string) string {
	return strings.TrimPrefix(strings.TrimPrefix(upstream, "refs/remotes/"), "refs/heads/")
}

// readTrack reads "ahead 2, behind 1", "gone" or nothing.
func readTrack(reference *domain.Reference, track string) {
	if track == "gone" {
		reference.UpstreamGone = true
		return
	}
	for _, part := range strings.Split(track, ",") {
		fields := strings.Fields(part)
		if len(fields) != 2 {
			continue
		}
		count, _ := strconv.Atoi(fields[1])
		switch fields[0] {
		case "ahead":
			reference.Ahead = count
		case "behind":
			reference.Behind = count
		}
	}
}

// List returns every branch, remote branch and tag, and what HEAD is.
func (service *Service) List(ctx context.Context, repositoryID string) (domain.References, error) {
	runner, err := service.git.Reader(repositoryID)
	if err != nil {
		return domain.References{}, err
	}
	output, err := runner.Run(ctx, "for-each-ref", "--format="+forEachReferenceFormat, "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return domain.References{}, gitFailure("could not read the branches", err)
	}
	result := domain.References{References: ParseReferences(output)}
	if branch, err := runner.Run(ctx, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		result.Branch = strings.TrimSpace(branch)
	} else {
		result.Detached = true
	}
	if head, err := runner.Run(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		result.Head = strings.TrimSpace(head)
	} else {
		result.Unborn = true
		result.Detached = false
	}
	return result, nil
}
