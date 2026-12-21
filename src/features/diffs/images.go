package diffs

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
)

// maximumPreviewedImageSize keeps huge images out of the interface.
const maximumPreviewedImageSize = 10 * 1024 * 1024

// imageMediaTypes are the image formats the webview can show, by extension.
var imageMediaTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".ico":  "image/x-icon",
	".svg":  "image/svg+xml",
}

// ImageVersions is an image before and after a change, as data URLs. A side is
// empty when the image does not exist there or is too large to show.
type ImageVersions struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// ReadImageVersions returns a changed image as it was and as it is. Staged
// changes go from HEAD to the index; unstaged changes go from the index to the
// worktree. The previous path is the one before a rename, or empty.
func ReadImageVersions(ctx context.Context, worktreePath string, path string, previousPath string, staged bool) (ImageVersions, error) {
	mediaType, err := imageMediaType(path)
	if err != nil {
		return ImageVersions{}, err
	}
	if previousPath == "" {
		previousPath = path
	}
	runner := gitcommand.NewRunner(worktreePath)
	if staged {
		return ImageVersions{
			Before: dataURL(mediaType, readRevision(ctx, runner, "HEAD:"+previousPath)),
			After:  dataURL(mediaType, readRevision(ctx, runner, ":"+path)),
		}, nil
	}
	after, err := readWorktreeFile(worktreePath, path)
	if err != nil {
		return ImageVersions{}, err
	}
	return ImageVersions{
		Before: dataURL(mediaType, readRevision(ctx, runner, ":"+previousPath)),
		After:  dataURL(mediaType, after),
	}, nil
}

// ReadImageVersionsAgainstBase returns a changed image as it was where the
// worktree left the base and as it is in the worktree, for review.
func ReadImageVersionsAgainstBase(ctx context.Context, worktreePath string, baseRevision string, path string, previousPath string) (ImageVersions, error) {
	mediaType, err := imageMediaType(path)
	if err != nil {
		return ImageVersions{}, err
	}
	if previousPath == "" {
		previousPath = path
	}
	runner := gitcommand.NewRunner(worktreePath)
	mergeBase, err := runner.Run(ctx, "merge-base", baseRevision, "HEAD")
	if err != nil {
		return ImageVersions{}, failures.Wrap(failures.KindGitFailed, "could not find where the branch left "+baseRevision, err)
	}
	after, err := readWorktreeFile(worktreePath, path)
	if err != nil {
		return ImageVersions{}, err
	}
	return ImageVersions{
		Before: dataURL(mediaType, readRevision(ctx, runner, strings.TrimSpace(mergeBase)+":"+previousPath)),
		After:  dataURL(mediaType, after),
	}, nil
}

func imageMediaType(path string) (string, error) {
	mediaType, image := imageMediaTypes[strings.ToLower(filepath.Ext(path))]
	if !image {
		return "", failures.New(failures.KindInvalidInput, path+" is not an image")
	}
	return mediaType, nil
}

// readRevision returns a file of a revision, or nothing when it is not there:
// git fails the same way for a file missing at that revision, a repository
// without commits and a file that was never staged.
func readRevision(ctx context.Context, runner *gitcommand.Runner, object string) []byte {
	output, err := runner.Run(ctx, "cat-file", "-s", object)
	if err != nil {
		return nil
	}
	size, err := strconv.Atoi(strings.TrimSpace(output))
	if err != nil || size > maximumPreviewedImageSize {
		return nil
	}
	content, err := runner.Run(ctx, "cat-file", "blob", object)
	if err != nil {
		return nil
	}
	return []byte(content)
}

func readWorktreeFile(worktreePath string, path string) ([]byte, error) {
	location := filepath.Join(worktreePath, path)
	information, err := os.Stat(location)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, failures.Wrap(failures.KindNotFound, "could not read "+path, err)
	}
	if information.IsDir() || information.Size() > maximumPreviewedImageSize {
		return nil, nil
	}
	content, err := os.ReadFile(location)
	if err != nil {
		return nil, failures.Wrap(failures.KindNotFound, "could not read "+path, err)
	}
	return content, nil
}

func dataURL(mediaType string, content []byte) string {
	if len(content) == 0 || len(content) > maximumPreviewedImageSize {
		return ""
	}
	return "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(content)
}
