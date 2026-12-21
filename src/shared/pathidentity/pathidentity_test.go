package pathidentity

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestWindowsKeyIgnoresTheCaseAndTheSeparators(t *testing.T) {
	want := windowsKey(`C:\dev\Tool`)
	for _, path := range []string{`c:\dev\tool`, "C:/dev/Tool", "c:/Dev/tool"} {
		if got := windowsKey(path); got != want {
			t.Errorf("windowsKey(%q) = %q, want %q", path, got, want)
		}
	}
	if windowsKey(`D:\dev\Tool`) == want {
		t.Error("another drive has the same key")
	}
}

func TestSameFollowsTheSystem(t *testing.T) {
	if !Same(filepath.Join("dev", "tool"), filepath.Join("dev", "other", "..", "tool")) {
		t.Error("the same folder written twice differs")
	}
	if got, want := Same("Tool", "tool"), runtime.GOOS == "windows"; got != want {
		t.Errorf("Same() ignoring the case = %t, want %t", got, want)
	}
}

func TestContains(t *testing.T) {
	folder := filepath.Join("dev", "tool")
	for path, want := range map[string]bool{
		folder:                            true,
		filepath.Join(folder, "source"):   true,
		filepath.Join("dev", "toolbox"):   false,
		filepath.Join("dev", "elsewhere"): false,
	} {
		if got := Contains(folder, path); got != want {
			t.Errorf("Contains(%q, %q) = %t, want %t", folder, path, got, want)
		}
	}
}
