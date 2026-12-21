package executablelookup

import (
	"reflect"
	"testing"
)

func TestParseMarkedPathIgnoresProfileOutput(t *testing.T) {
	output := "Welcome!\n" + pathMarker + "/usr/bin:/opt/homebrew/bin" + pathMarker + "\nbye"

	directories := parseMarkedPath(output)

	expected := []string{"/usr/bin", "/opt/homebrew/bin"}
	if !reflect.DeepEqual(directories, expected) {
		t.Fatalf("parseMarkedPath() = %v, want %v", directories, expected)
	}
}

func TestParseMarkedPathWithoutMarker(t *testing.T) {
	if directories := parseMarkedPath("no marker here"); directories != nil {
		t.Fatalf("parseMarkedPath() = %v, want nil", directories)
	}
}
