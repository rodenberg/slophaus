package commitmessage

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"slophaus/src/features/secretscan"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/gitcommand"
	"slophaus/src/shared/gittest"
)

type repository string

func (path repository) Reader(string) (*gitcommand.Runner, error) {
	return gitcommand.NewRunner(string(path)), nil
}

type preferences map[string]string

func (values preferences) Get(key string) string { return values[key] }

type memory map[string]string

func (store memory) Get(name string) (string, bool, error) {
	value, found := store[name]
	return value, found, nil
}
func (store memory) Set(name, value string) error { store[name] = value; return nil }
func (store memory) Delete(name string) error     { delete(store, name); return nil }

// server answers every chat with the reply and records what was asked.
func server(t *testing.T, reply string, asked *string, authorization *string) *httptest.Server {
	t.Helper()
	created := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		*asked = string(body)
		*authorization = request.Header.Get("Authorization")
		if direct := request.Header.Get(directHeader); direct != "" {
			t.Errorf("%s = %q was sent to a server that is not Delphi", directHeader, direct)
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": reply}}},
		})
	}))
	t.Cleanup(created.Close)
	return created
}

func newService(directory string, values preferences) *Service {
	withheld := func(path string) bool { _, found := secretscan.MatchFile(path); return found }
	return NewService(repository(directory), values, memory{}, secretscan.Redact, withheld)
}

func TestGenerate(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	token := "ghp_" + strings.Repeat("a1B2", 10)
	gittest.WriteFile(t, directory, "main.go", "package main\n// "+token+"\n")
	gittest.WriteFile(t, directory, ".env", "HIDDEN_VALUE=hunter2\n")
	gittest.WriteFile(t, directory, "unstaged.txt", "NOT_STAGED\n")
	gittest.Run(t, directory, "add", "main.go", ".env")

	var asked, authorization string
	model := server(t, "<think>hmm</think>\n```\nAdd main\n```", &asked, &authorization)
	service := newService(directory, preferences{addressSetting: model.URL + "/v1/", modelSetting: "writer"})
	if err := service.SetAPIKey("local-key"); err != nil {
		t.Fatal(err)
	}

	message, err := service.Generate(context.Background(), "id", false)
	if err != nil {
		t.Fatal(err)
	}
	if message != "Add main" {
		t.Errorf("message = %q", message)
	}
	if authorization != "Bearer local-key" {
		t.Errorf("authorization = %q", authorization)
	}
	for _, expected := range []string{`"writer"`, "package main", ".env (contents withheld)", "initial commit"} {
		if !strings.Contains(asked, expected) {
			t.Errorf("request lacks %q:\n%s", expected, asked)
		}
	}
	for _, private := range []string{token, "hunter2", "NOT_STAGED"} {
		if strings.Contains(asked, private) {
			t.Errorf("request leaks %q", private)
		}
	}
}

func TestGenerateAmendingTheFirstCommit(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	var asked, authorization string
	model := server(t, "Start the project", &asked, &authorization)
	service := newService(directory, preferences{addressSetting: model.URL, modelSetting: "writer"})

	if _, err := service.Generate(context.Background(), "id", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "README.md") {
		t.Errorf("the first commit is missing:\n%s", asked)
	}
}

func TestGenerateNeedsAModelAndStagedChanges(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	for _, values := range []preferences{{}, {modelSetting: "writer", addressSetting: "http://localhost:1"}} {
		_, err := newService(directory, values).Generate(context.Background(), "id", false)
		if !failures.Is(err, failures.KindInvalidInput) {
			t.Errorf("%v: error = %v", values, err)
		}
	}
}

// Delphi's personas are listed alone, are asked directly, get the repository as
// their folder, and are asked again without it when they take none.
func TestDelphiPersonas(t *testing.T) {
	gittest.Isolate(t)
	directory := gittest.NewRepository(t)
	gittest.WriteFile(t, directory, "a.txt", "a\n")
	gittest.Run(t, directory, "add", "a.txt")
	var folders []string
	usesTools := true
	stub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/v1/models" {
			_, _ = io.WriteString(writer, `{"data":[{"id":"writer","owned_by":"delphi"},{"id":"ollama/x","owned_by":"ollama"}]}`)
			return
		}
		if direct := request.Header.Get(directHeader); direct != "true" {
			t.Errorf("%s = %q, want true", directHeader, direct)
		}
		folder := request.Header.Get(folderHeader)
		folders = append(folders, folder)
		if folder != "" && !usesTools {
			writer.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(writer, `{"error":{"message":"`+noFolder+`"}}`)
			return
		}
		_, _ = io.WriteString(writer, `{"choices":[{"message":{"content":"Add a"}}]}`)
	}))
	t.Cleanup(stub.Close)
	service := newService(directory, preferences{providerSetting: delphi, addressSetting: stub.URL, modelSetting: "writer"})

	models, err := service.Models(context.Background())
	if err != nil || len(models) != 1 || models[0] != "writer" {
		t.Fatalf("models = %v, %v", models, err)
	}
	for _, tools := range []bool{true, false} {
		usesTools = tools
		if message, err := service.Generate(context.Background(), "id", false); err != nil || message != "Add a" {
			t.Fatalf("tools %v: %q, %v", tools, message, err)
		}
	}
	if expected := []string{directory, directory, ""}; !slices.Equal(folders, expected) {
		t.Errorf("folders = %v, want %v", folders, expected)
	}
}

func TestDelphiAddresses(t *testing.T) {
	cases := []struct {
		address string
		base    string
		local   bool
	}{
		{"", "http://127.0.0.1:8100/v1", true},
		{"http://127.0.0.1:8100", "http://127.0.0.1:8100/v1", true},
		{"http://localhost:8100/v1/", "http://localhost:8100/v1", true},
		{"http://studio.local:8100", "http://studio.local:8100/v1", false},
		{"http://studio.local:8100/p/sauron/v1/chat/completions", "http://studio.local:8100/p/sauron/v1", false},
	}
	for _, tc := range cases {
		service := newService("", preferences{providerSetting: delphi, addressSetting: tc.address, modelSetting: "sauron"})
		base, _, local, err := service.base()
		if err != nil || base != tc.base || local != tc.local {
			t.Errorf("%q: base = %q, local = %v, err = %v; want %q, %v", tc.address, base, local, err, tc.base, tc.local)
		}
	}
	service := newService("", preferences{providerSetting: delphi, addressSetting: "ftp://studio.local", modelSetting: "sauron"})
	if _, _, _, err := service.base(); !failures.Is(err, failures.KindInvalidInput) {
		t.Errorf("error = %v", err)
	}
}
