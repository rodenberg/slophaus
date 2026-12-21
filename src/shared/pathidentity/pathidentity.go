// Package pathidentity tells whether two paths name the same folder, however
// they are written. Windows ignores the case: one tool reports c:\tool and
// another C:/tool for the same folder.
package pathidentity

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Key returns the same text for every way to write a path. It serves to
// compare paths, never to open or to show them.
func Key(path string) string {
	cleaned := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return windowsKey(cleaned)
	}
	return cleaned
}

// Same reports whether both paths name the same folder.
func Same(first string, second string) bool {
	return Key(first) == Key(second)
}

// Contains reports whether path is the folder or lies under it.
func Contains(folder string, path string) bool {
	folderKey, pathKey := Key(folder), Key(path)
	separator := string(filepath.Separator)
	return pathKey == folderKey || strings.HasPrefix(pathKey, strings.TrimSuffix(folderKey, separator)+separator)
}

func windowsKey(path string) string {
	return strings.ToLower(strings.ReplaceAll(path, "/", `\`))
}
