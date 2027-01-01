package gitcommand

import "strings"

// LiteralPath makes a path safe to give git after "--", where git would
// otherwise read a name such as app/[id].tsx as a pattern that also matches
// app/i.tsx. Plain names stay as they are, so commands remain readable.
func LiteralPath(path string) string {
	if strings.HasPrefix(path, ":") || strings.ContainsAny(path, `*?[\`) {
		return ":(literal)" + path
	}
	return path
}

// LiteralPaths is LiteralPath for several paths.
func LiteralPaths(paths []string) []string {
	literal := make([]string, 0, len(paths))
	for _, path := range paths {
		literal = append(literal, LiteralPath(path))
	}
	return literal
}
