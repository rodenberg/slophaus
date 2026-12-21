// Package helperchannel connects the helper subcommands of the Slophaus
// binary (askpass, run by git or ssh) to the running application over a Unix
// socket, with a token that changes at every launch (section 10.5).
package helperchannel

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Environment variables the helper reads.
const (
	SocketVariable = "SLOPHAUS_HELPER_SOCKET"
	TokenVariable  = "SLOPHAUS_HELPER_TOKEN"
	// HelperVariable names the helper role of a run of the binary.
	HelperVariable = "SLOPHAUS_HELPER"
)

const (
	socketFileName = "helper.sock"
	tokenFileName  = "token"
	tokenBytes     = 32
	privateMode    = 0o600
	// maximumSocketPath is the length macOS allows for a socket path.
	maximumSocketPath = 100
)

// Request is a question a helper sends to the application.
type Request struct {
	Token    string            `json:"token"`
	Kind     string            `json:"kind"`
	Argument string            `json:"argument"`
	Context  map[string]string `json:"context"`
}

// Response is the application's answer.
type Response struct {
	Value     string `json:"value"`
	Cancelled bool   `json:"cancelled"`
	Error     string `json:"error"`
}

// Handler answers a request; it may block until the user answers.
type Handler func(ctx context.Context, request Request) Response

// Server accepts helper connections.
type Server struct {
	socketPath string
	token      string
	listener   net.Listener
	handler    Handler
	cancel     context.CancelFunc
	waiting    sync.WaitGroup
}

// Listen opens the socket in the directory and writes a fresh token file
// only the user can read.
func Listen(directory string, handler Handler) (*Server, error) {
	socketPath := filepath.Join(directory, socketFileName)
	if len(socketPath) > maximumSocketPath {
		shorter, err := os.MkdirTemp("", "slophaus-helper-")
		if err != nil {
			return nil, fmt.Errorf("creating a helper directory: %w", err)
		}
		socketPath = filepath.Join(shorter, socketFileName)
	}
	_ = os.Remove(socketPath)
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(directory, tokenFileName), []byte(token), privateMode); err != nil {
		return nil, fmt.Errorf("writing the helper token: %w", err)
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("opening the helper socket: %w", err)
	}
	_ = os.Chmod(socketPath, privateMode)
	ctx, cancel := context.WithCancel(context.Background())
	server := &Server{socketPath: socketPath, token: token, listener: listener, handler: handler, cancel: cancel}
	go server.accept(ctx)
	return server, nil
}

func newToken() (string, error) {
	random := make([]byte, tokenBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("making the helper token: %w", err)
	}
	return hex.EncodeToString(random), nil
}

// Environment returns the variables a helper needs to reach this server.
func (server *Server) Environment() []string {
	return []string{SocketVariable + "=" + server.socketPath, TokenVariable + "=" + server.token}
}

// Close stops accepting and waits for open requests to end.
func (server *Server) Close() {
	server.cancel()
	_ = server.listener.Close()
	server.waiting.Wait()
	_ = os.Remove(server.socketPath)
}

func (server *Server) accept(ctx context.Context) {
	for {
		connection, err := server.listener.Accept()
		if err != nil {
			return
		}
		server.waiting.Add(1)
		go func() {
			defer server.waiting.Done()
			server.serve(ctx, connection)
		}()
	}
}

func (server *Server) serve(ctx context.Context, connection net.Conn) {
	defer connection.Close()
	var request Request
	if err := json.NewDecoder(bufio.NewReader(connection)).Decode(&request); err != nil {
		return
	}
	if subtle.ConstantTimeCompare([]byte(request.Token), []byte(server.token)) != 1 {
		_ = json.NewEncoder(connection).Encode(Response{Error: "invalid token"})
		return
	}
	// The request ends when the helper hangs up, for example when git is
	// cancelled while a prompt is open.
	requestContext, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		buffer := make([]byte, 1)
		_, _ = connection.Read(buffer)
		cancel()
	}()
	response := server.handler(requestContext, request)
	_ = json.NewEncoder(connection).Encode(response)
}

// ErrNotConfigured is returned by Ask when the environment names no server.
var ErrNotConfigured = errors.New("no Slophaus helper channel in the environment")

// Ask sends a request to the server named by the environment and waits for
// the answer.
func Ask(kind string, argument string, context map[string]string, timeout time.Duration) (Response, error) {
	socketPath, token := os.Getenv(SocketVariable), os.Getenv(TokenVariable)
	if socketPath == "" || token == "" {
		return Response{}, ErrNotConfigured
	}
	connection, err := net.DialTimeout("unix", socketPath, 5*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("reaching Slophaus: %w", err)
	}
	defer connection.Close()
	if timeout > 0 {
		_ = connection.SetDeadline(time.Now().Add(timeout))
	}
	if err := json.NewEncoder(connection).Encode(Request{Token: token, Kind: kind, Argument: argument, Context: context}); err != nil {
		return Response{}, fmt.Errorf("asking Slophaus: %w", err)
	}
	var response Response
	if err := json.NewDecoder(connection).Decode(&response); err != nil {
		return Response{}, fmt.Errorf("reading the answer of Slophaus: %w", err)
	}
	if response.Error != "" {
		return response, errors.New(response.Error)
	}
	return response, nil
}
