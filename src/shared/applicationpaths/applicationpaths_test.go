package applicationpaths

import (
	"path/filepath"
	"testing"
)

func TestTheDataCanLiveInAnotherFolder(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "fresh")
	t.Setenv(dataDirectoryVariable, directory)
	paths, err := Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if paths.Root != directory || paths.DatabaseFile() != filepath.Join(directory, "slophaus.db") {
		t.Fatalf("paths = %+v, want them under %s", paths, directory)
	}
}
