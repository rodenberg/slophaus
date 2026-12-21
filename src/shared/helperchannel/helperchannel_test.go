package helperchannel

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAskReachesTheServer(t *testing.T) {
	directory, err := os.MkdirTemp("", "hc")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(directory)
	server, err := Listen(directory, func(_ context.Context, request Request) Response {
		return Response{Value: strings.ToUpper(request.Argument)}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	for _, variable := range server.Environment() {
		name, value, _ := strings.Cut(variable, "=")
		t.Setenv(name, value)
	}

	response, err := Ask("askpass", "password:", nil, time.Second)
	if err != nil || response.Value != "PASSWORD:" {
		t.Fatalf("response = %+v, %v", response, err)
	}

	t.Setenv(TokenVariable, "wrong")
	if _, err := Ask("askpass", "x", nil, time.Second); err == nil {
		t.Fatal("a wrong token was accepted")
	}
}

func TestAskWithoutAServer(t *testing.T) {
	t.Setenv(SocketVariable, "")
	if _, err := Ask("askpass", "x", nil, time.Second); err != ErrNotConfigured {
		t.Fatalf("err = %v", err)
	}
}
