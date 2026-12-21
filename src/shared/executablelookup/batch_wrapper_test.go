package executablelookup

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const wrapperHead = "@ECHO off\r\nGOTO start\r\n:find_dp0\r\nSET dp0=%~dp0\r\nEXIT /b\r\n:start\r\nSETLOCAL\r\nCALL :find_dp0\r\n"

const nodeWrapperHead = wrapperHead + "\r\nIF EXIST \"%dp0%\\node.exe\" (\r\n  SET \"_prog=%dp0%\\node.exe\"\r\n) ELSE (\r\n" +
	"  SET \"_prog=node\"\r\n  SET PATHEXT=%PATHEXT:;.JS;=;%\r\n)\r\n\r\n" +
	"endLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & "

func TestWithoutBatchWrapper(t *testing.T) {
	directory := t.TempDir()
	program := filepath.Join(directory, "node_modules", "@anthropic-ai", "claude-code", "bin", "claude.exe")
	script := filepath.Join(directory, "node_modules", "codex", "bin", "codex.js")
	node := filepath.Join(directory, "node.exe")
	for _, path := range []string{program, script, node} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string]struct {
		file    string
		content string
		want    []string
	}{
		"program":             {"claude.cmd", wrapperHead + "\"%dp0%\\node_modules\\@anthropic-ai\\claude-code\\bin\\claude.exe\"   %*\r\n", []string{program}},
		"upper case":          {"other.CMD", wrapperHead + "\"%dp0%\\node_modules\\@anthropic-ai\\claude-code\\bin\\claude.exe\"   %*\r\n", []string{program}},
		"script":              {"codex.cmd", nodeWrapperHead + "\"%_prog%\"  \"%dp0%\\node_modules\\codex\\bin\\codex.js\" %*\r\n", []string{node, script}},
		"script with options": {"codex2.cmd", nodeWrapperHead + "\"%_prog%\" --no-warnings \"%dp0%\\node_modules\\codex\\bin\\codex.js\" %*\r\n", []string{node, "--no-warnings", script}},
		"missing target":      {"gone.cmd", wrapperHead + "\"%dp0%\\node_modules\\gone.exe\"   %*\r\n", nil},
		"another batch file":  {"mine.cmd", "@echo off\r\nset KEY=1\r\nclaude %*\r\n", nil},
		"not a batch file":    {"claude.exe", "", nil},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(directory, testCase.file)
			if err := os.WriteFile(path, []byte(testCase.content), 0o755); err != nil {
				t.Fatal(err)
			}
			want := testCase.want
			if want == nil {
				want = []string{path}
			}
			resolved, leading := WithoutBatchWrapper(path)
			if got := append([]string{resolved}, leading...); !reflect.DeepEqual(got, want) {
				t.Fatalf("WithoutBatchWrapper() = %s, want %s", strings.Join(got, " "), strings.Join(want, " "))
			}
		})
	}
}
