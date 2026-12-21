// Package gitconfiguration reads and writes Git's own configuration, which
// Slophaus never copies into its database: the terminal and the window then
// always agree (section 9.1).
package gitconfiguration

import (
	"context"
	"strings"

	"slophaus/src/shared/gitcommand"
)

// Scope tells which configuration file a value lives in.
type Scope string

// Scopes.
const (
	ScopeGlobal     Scope = "global"
	ScopeRepository Scope = "local"
	ScopeAny        Scope = ""
)

// Value is a configuration value and where it comes from.
type Value struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Scope string `json:"scope"`
	Set   bool   `json:"set"`
}

func scopeArguments(scope Scope) []string {
	if scope == ScopeAny {
		return nil
	}
	return []string{"--" + string(scope)}
}

// Get returns a value, read from the given scope or from wherever git finds
// it first.
func Get(ctx context.Context, runner *gitcommand.Runner, scope Scope, key string) Value {
	arguments := append([]string{"config", "--show-scope"}, scopeArguments(scope)...)
	output, err := runner.Run(ctx, append(arguments, "--get", key)...)
	if err != nil {
		return Value{Key: key}
	}
	foundScope, value, _ := strings.Cut(strings.TrimRight(output, "\n"), "\t")
	return Value{Key: key, Value: value, Scope: foundScope, Set: true}
}

// GetAll returns every key and value under a prefix such as "gitflow.".
func GetAll(ctx context.Context, runner *gitcommand.Runner, scope Scope, pattern string) map[string]string {
	arguments := append([]string{"config", "-z"}, scopeArguments(scope)...)
	output, err := runner.Run(ctx, append(arguments, "--get-regexp", pattern)...)
	values := map[string]string{}
	if err != nil {
		return values
	}
	for _, entry := range strings.Split(output, "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		if key != "" {
			values[key] = value
		}
	}
	return values
}

// SetArguments are the arguments that write a value.
func SetArguments(scope Scope, key string, value string) []string {
	if scope == ScopeAny {
		scope = ScopeRepository
	}
	return append(append([]string{"config"}, scopeArguments(scope)...), key, value)
}

// UnsetArguments are the arguments that remove a value.
func UnsetArguments(scope Scope, key string) []string {
	if scope == ScopeAny {
		scope = ScopeRepository
	}
	return append(append([]string{"config"}, scopeArguments(scope)...), "--unset-all", key)
}

// Set writes a value.
func Set(ctx context.Context, runner *gitcommand.Runner, scope Scope, key string, value string) error {
	_, err := runner.Run(ctx, SetArguments(scope, key, value)...)
	return err
}

// Unset removes a value; a missing one is not an error.
func Unset(ctx context.Context, runner *gitcommand.Runner, scope Scope, key string) error {
	_, err := runner.Run(ctx, UnsetArguments(scope, key)...)
	if commandError, ok := gitcommand.AsCommandError(err); ok && commandError.ExitCode == 5 {
		return nil
	}
	return err
}

// Bool reads a boolean value the way git does.
func Bool(ctx context.Context, runner *gitcommand.Runner, key string) (bool, bool) {
	output, err := runner.Run(ctx, "config", "--type=bool", "--get", key)
	if err != nil {
		return false, false
	}
	return strings.TrimSpace(output) == "true", true
}
