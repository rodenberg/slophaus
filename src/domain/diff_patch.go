package domain

import (
	"fmt"
	"strings"
)

// NoNewlineMarker is the line git writes after a line missing its final
// newline.
const NoNewlineMarker = `\ No newline at end of file`

// Patch writes a patch holding one hunk of a file, which
// `git apply` accepts to stage, unstage or discard that hunk alone.
func (hunk Hunk) Patch(path string) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", path, path, path, path)
	fmt.Fprintf(&builder, "@@ -%d,%d +%d,%d @@\n", hunk.OldStart, hunk.OldLines, hunk.NewStart, hunk.NewLines)
	for _, line := range hunk.Lines {
		switch line.Kind {
		case DiffLineKindAddition:
			builder.WriteString("+" + line.Content + "\n")
		case DiffLineKindDeletion:
			builder.WriteString("-" + line.Content + "\n")
		default:
			builder.WriteString(" " + line.Content + "\n")
		}
		if line.NoNewlineAtEndOld && line.Kind != DiffLineKindAddition || line.NoNewlineAtEndNew && line.Kind == DiffLineKindAddition {
			builder.WriteString(NoNewlineMarker + "\n")
		}
	}
	return builder.String()
}

// PatchOfLines writes a patch holding only the selected lines of a hunk
// (indexes into Lines), for staging, unstaging or discarding single lines
// (section 10.8). A patch meant to be applied forward drops the unselected
// additions and keeps the unselected deletions as context; one meant for
// `git apply --reverse` does the opposite. It returns false when the
// selection leaves no change.
func (hunk Hunk) PatchOfLines(path string, selected []int, reverse bool) (string, bool) {
	chosen := map[int]bool{}
	for _, index := range selected {
		chosen[index] = true
	}
	var body strings.Builder
	oldCount, newCount, changes := 0, 0, 0
	for index, line := range hunk.Lines {
		prefix := " "
		switch line.Kind {
		case DiffLineKindAddition:
			switch {
			case chosen[index]:
				prefix = "+"
			case reverse:
				prefix = " "
			default:
				continue
			}
		case DiffLineKindDeletion:
			switch {
			case chosen[index]:
				prefix = "-"
			case !reverse:
				prefix = " "
			default:
				continue
			}
		}
		switch prefix {
		case "+":
			newCount++
			changes++
		case "-":
			oldCount++
			changes++
		default:
			oldCount++
			newCount++
		}
		body.WriteString(prefix + line.Content + "\n")
		missingNewline := line.NoNewlineAtEndNew && line.Kind != DiffLineKindDeletion || line.NoNewlineAtEndOld && line.Kind == DiffLineKindDeletion
		if missingNewline && (prefix != " " || line.Kind == DiffLineKindContext) {
			body.WriteString(NoNewlineMarker + "\n")
		}
	}
	if changes == 0 {
		return "", false
	}
	var builder strings.Builder
	fmt.Fprintf(&builder, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", path, path, path, path)
	fmt.Fprintf(&builder, "@@ -%d,%d +%d,%d @@\n", hunk.OldStart, oldCount, hunk.NewStart, newCount)
	builder.WriteString(body.String())
	return builder.String(), true
}
