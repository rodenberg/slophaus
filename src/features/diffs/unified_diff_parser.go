package diffs

import (
	"strconv"
	"strings"

	"slophaus/src/domain"
)

// ParseUnifiedDiff reads the output of `git diff` into file changes.
func ParseUnifiedDiff(output string) []domain.FileChange {
	parser := diffParser{}
	for _, line := range strings.Split(output, "\n") {
		parser.read(strings.TrimSuffix(line, "\r"))
	}
	parser.finishFile()
	return parser.changes
}

type diffParser struct {
	changes []domain.FileChange
	file    *domain.FileChange
	hunk    *domain.Hunk
	oldLine int
	newLine int
}

func (parser *diffParser) read(line string) {
	switch {
	case strings.HasPrefix(line, "diff --git "):
		parser.finishFile()
		oldPath, newPath := splitDiffHeader(strings.TrimPrefix(line, "diff --git "))
		parser.file = &domain.FileChange{Path: newPath, PreviousPath: oldPath, Status: domain.FileChangeStatusModified, Hunks: []domain.Hunk{}}
	case parser.file == nil:
		return
	case parser.hunk == nil:
		parser.readFileHeader(line)
	default:
		parser.readHunkLine(line)
	}
}

func (parser *diffParser) readFileHeader(line string) {
	file := parser.file
	switch {
	case strings.HasPrefix(line, "new file mode"):
		file.Status = domain.FileChangeStatusAdded
	case strings.HasPrefix(line, "deleted file mode"):
		file.Status = domain.FileChangeStatusDeleted
	case strings.HasPrefix(line, "rename from "):
		file.PreviousPath = strings.TrimPrefix(line, "rename from ")
		file.Status = domain.FileChangeStatusRenamed
	case strings.HasPrefix(line, "rename to "):
		file.Path = strings.TrimPrefix(line, "rename to ")
		file.Status = domain.FileChangeStatusRenamed
	case strings.HasPrefix(line, "old mode "):
		file.Summary = "File mode changed from " + strings.TrimPrefix(line, "old mode ")
	case strings.HasPrefix(line, "new mode "):
		file.Summary += " to " + strings.TrimPrefix(line, "new mode ")
	case strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch":
		file.Binary = true
	case strings.HasPrefix(line, "--- "):
		if path := stripPrefix(strings.TrimPrefix(line, "--- "), "a/"); path != "" {
			file.PreviousPath = path
		}
	case strings.HasPrefix(line, "+++ "):
		if path := stripPrefix(strings.TrimPrefix(line, "+++ "), "b/"); path != "" {
			file.Path = path
		}
	case strings.HasPrefix(line, "@@"):
		parser.startHunk(line)
	}
}

func (parser *diffParser) readHunkLine(line string) {
	switch {
	case strings.HasPrefix(line, "@@"):
		parser.startHunk(line)
	case line == domain.NoNewlineMarker:
		parser.markNoNewline()
	case strings.HasPrefix(line, "+"):
		parser.appendLine(domain.DiffLine{Kind: domain.DiffLineKindAddition, Content: line[1:], NewNumber: parser.newLine})
		parser.newLine++
	case strings.HasPrefix(line, "-"):
		parser.appendLine(domain.DiffLine{Kind: domain.DiffLineKindDeletion, Content: line[1:], OldNumber: parser.oldLine})
		parser.oldLine++
	case strings.HasPrefix(line, " "):
		parser.appendLine(domain.DiffLine{Kind: domain.DiffLineKindContext, Content: line[1:], OldNumber: parser.oldLine, NewNumber: parser.newLine})
		parser.oldLine++
		parser.newLine++
	}
}

func (parser *diffParser) startHunk(header string) {
	parser.finishHunk()
	oldStart, oldLines, newStart, newLines := parseHunkHeader(header)
	parser.hunk = &domain.Hunk{Header: header, OldStart: oldStart, OldLines: oldLines, NewStart: newStart, NewLines: newLines, Lines: []domain.DiffLine{}}
	parser.oldLine = oldStart
	parser.newLine = newStart
}

func (parser *diffParser) appendLine(line domain.DiffLine) {
	parser.hunk.Lines = append(parser.hunk.Lines, line)
}

func (parser *diffParser) markNoNewline() {
	lines := parser.hunk.Lines
	if len(lines) == 0 {
		return
	}
	last := &lines[len(lines)-1]
	switch last.Kind {
	case domain.DiffLineKindDeletion:
		last.NoNewlineAtEndOld = true
	case domain.DiffLineKindAddition:
		last.NoNewlineAtEndNew = true
	default:
		last.NoNewlineAtEndOld = true
		last.NoNewlineAtEndNew = true
	}
}

func (parser *diffParser) finishHunk() {
	if parser.hunk != nil && parser.file != nil {
		parser.file.Hunks = append(parser.file.Hunks, *parser.hunk)
	}
	parser.hunk = nil
}

func (parser *diffParser) finishFile() {
	parser.finishHunk()
	if parser.file != nil {
		if parser.file.Status != domain.FileChangeStatusRenamed && parser.file.PreviousPath == parser.file.Path {
			parser.file.PreviousPath = ""
		}
		parser.file.CountLines()
		markSubmodule(parser.file)
		parser.changes = append(parser.changes, *parser.file)
	}
	parser.file = nil
}

// parseHunkHeader reads "@@ -oldStart,oldLines +newStart,newLines @@"; a
// missing count means one line.
func parseHunkHeader(header string) (int, int, int, int) {
	fields := strings.Fields(header)
	if len(fields) < 3 {
		return 0, 0, 0, 0
	}
	oldStart, oldLines := parseRange(strings.TrimPrefix(fields[1], "-"))
	newStart, newLines := parseRange(strings.TrimPrefix(fields[2], "+"))
	return oldStart, oldLines, newStart, newLines
}

func parseRange(text string) (int, int) {
	startText, countText, hasCount := strings.Cut(text, ",")
	start, _ := strconv.Atoi(startText)
	if !hasCount {
		return start, 1
	}
	count, _ := strconv.Atoi(countText)
	return start, count
}

// splitDiffHeader reads "a/old b/new". Paths may contain spaces, so when both
// sides are equal the header is split in its middle.
func splitDiffHeader(header string) (string, string) {
	if len(header) > 4 && strings.HasPrefix(header, "a/") {
		middle := len(header) / 2
		if header[middle] == ' ' && header[2:middle] == header[middle+3:] {
			return header[2:middle], header[middle+3:]
		}
	}
	oldPart, newPart, found := strings.Cut(header, " b/")
	if !found {
		return header, header
	}
	return strings.TrimPrefix(oldPart, "a/"), newPart
}

func stripPrefix(path string, prefix string) string {
	if path == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSuffix(path, "\t"), prefix)
}

// markSubmodule turns a submodule pointer change into one line of text.
func markSubmodule(file *domain.FileChange) {
	if len(file.Hunks) != 1 {
		return
	}
	var before, after string
	for _, line := range file.Hunks[0].Lines {
		if !strings.HasPrefix(line.Content, "Subproject commit ") {
			return
		}
		hash := strings.TrimSpace(strings.TrimPrefix(line.Content, "Subproject commit "))
		if len(hash) > 7 {
			hash = hash[:7]
		}
		if line.Kind == domain.DiffLineKindDeletion {
			before = hash
		} else {
			after = hash
		}
	}
	file.Submodule = true
	file.Summary = "Submodule moved from " + before + " to " + after
}
