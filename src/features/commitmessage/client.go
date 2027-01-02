package commitmessage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"slophaus/src/shared/failures"
)

const (
	// A persona that reads files takes a while.
	requestTimeout  = 5 * time.Minute
	listTimeout     = 5 * time.Second
	maximumResponse = 4 * 1024 * 1024

	// delphi is the provider whose personas are asked, and what Delphi says
	// owns them in its model list.
	delphi        = "delphi"
	delphiAddress = "http://127.0.0.1:8100"
	// folderHeader tells Delphi which folder a persona works in.
	folderHeader = "X-Delphi-Folder"
	// directHeader tells Delphi to pass the request straight to the model,
	// without evaluating its prompt actions first.
	directHeader = "X-Delphi-Direct"
	// noFolder is how Delphi refuses a folder for a persona without tools.
	noFolder = "A folder only works with a persona that uses tools"
)

// client does not follow redirects, which could take the changes or the key
// somewhere that was not chosen.
var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

// Models lists what can be chosen: Delphi's personas, or every model of
// another server.
func (service *Service) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	var listed struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := service.call(ctx, http.MethodGet, "models", "", nil, &listed); err != nil {
		return nil, err
	}
	models := []string{}
	personasOnly := service.preferences.Get(providerSetting) == delphi
	for _, model := range listed.Data {
		if !personasOnly || model.OwnedBy == delphi {
			models = append(models, model.ID)
		}
	}
	slices.Sort(models)
	return models, nil
}

// HasAPIKey reports whether a key is saved. The key itself never goes back to
// the window.
func (service *Service) HasAPIKey() (bool, error) {
	_, found, err := service.secrets.Get(secretName)
	return found, err
}

// SetAPIKey saves the key; an empty one removes it.
func (service *Service) SetAPIKey(key string) error {
	if key = strings.TrimSpace(key); key == "" {
		return service.secrets.Delete(secretName)
	}
	if strings.ContainsAny(key, "\r\n") {
		return failures.New(failures.KindInvalidInput, "the key must be a single line")
	}
	return service.secrets.Set(secretName, key)
}

// complete asks the model. A Delphi persona is also told the folder to work in,
// when there is one and Delphi is on this computer.
func (service *Service) complete(ctx context.Context, model string, folder string, messages []chatMessage) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if service.preferences.Get(providerSetting) != delphi {
		folder = ""
	}
	request := chatRequest{Model: model, Messages: messages}
	var response chatResponse
	err := service.call(ctx, http.MethodPost, "chat/completions", folder, request, &response)
	// A persona without tools takes no folder; it answers from the diff alone.
	if folder != "" && err != nil && strings.Contains(err.Error(), noFolder) {
		err = service.call(ctx, http.MethodPost, "chat/completions", "", request, &response)
	}
	if err != nil {
		return "", err
	}
	if len(response.Choices) == 0 {
		return "", failures.New(failures.KindInvalidInput, "the model server returned no answer")
	}
	return response.Choices[0].Message.Content, nil
}

// base is the address requests go to, and whether that server is this
// computer. A Delphi address may be the computer's, the usual one or a full
// persona address such as http://studio.local:8100/p/sauron/v1/chat/completions.
func (service *Service) base() (string, *url.URL, bool, error) {
	base := strings.TrimRight(strings.TrimSpace(service.preferences.Get(addressSetting)), "/")
	isDelphi := service.preferences.Get(providerSetting) == delphi
	if isDelphi {
		if base == "" {
			base = delphiAddress
		}
		base = strings.TrimSuffix(base, "/chat/completions")
		base = strings.TrimSuffix(base, "/models")
		base = strings.TrimSuffix(base, "/v1") + "/v1"
	}
	address, err := url.Parse(base)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
		return "", nil, false, failures.New(failures.KindInvalidInput, "enter a server address that starts with http:// or https://")
	}
	return base, address, isLocal(address.Hostname()), nil
}

// isLocal tells whether a host name or address is this computer.
func isLocal(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// call sends one request to the server and decodes its JSON answer. The
// folder is named only to a server on this computer, since a server elsewhere
// cannot read it and would be told a path on this machine.
func (service *Service) call(ctx context.Context, method string, path string, folder string, body any, into any) error {
	base, address, local, err := service.base()
	if err != nil {
		return err
	}
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding the request: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+"/"+path, payload)
	if err != nil {
		return fmt.Errorf("building the request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if service.preferences.Get(providerSetting) == delphi {
		request.Header.Set(directHeader, "true")
	}
	if folder != "" && local {
		request.Header.Set(folderHeader, folder)
	}
	key, found, err := service.secrets.Get(secretName)
	if err != nil {
		return err
	}
	if found {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return failures.Wrap(failures.KindCancelled, "cancelled", err)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return failures.Wrap(failures.KindTimedOut, "the model server took too long to answer", err)
		}
		return failures.Wrap(failures.KindHostUnreachable, "could not reach "+address.Host+". Is Delphi (or your model server) running?", err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maximumResponse))
	if err != nil {
		return failures.Wrap(failures.KindHostUnreachable, "the answer from the model server was cut off", err)
	}
	if response.StatusCode != http.StatusOK {
		return failures.New(failures.KindInvalidInput, fmt.Sprintf("the model server answered %d: %s", response.StatusCode, serverMessage(content)))
	}
	if err := json.Unmarshal(content, into); err != nil {
		return failures.Wrap(failures.KindInvalidInput, "the model server's answer was not understood. Check the server address", err)
	}
	return nil
}

// serverMessage picks the message out of an OpenAI style error.
func serverMessage(content []byte) string {
	var failure struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(content, &failure) == nil && failure.Error.Message != "" {
		return cut(failure.Error.Message, 300)
	}
	return cut(strings.TrimSpace(string(content)), 300)
}

var (
	thinking = regexp.MustCompile(`(?s)<think(ing)?>.*?</think(ing)?>`)
	fenced   = regexp.MustCompile("(?s)^```[a-zA-Z]*\n(.*?)\n?```$")
)

// clean removes what models add around a message despite being asked not to.
func clean(reply string) string {
	message := strings.TrimSpace(thinking.ReplaceAllString(reply, ""))
	if found := fenced.FindStringSubmatch(message); found != nil {
		message = strings.TrimSpace(found[1])
	}
	if len(message) > 1 && strings.HasPrefix(message, `"`) && strings.HasSuffix(message, `"`) && strings.Count(message, `"`) == 2 {
		message = strings.TrimSpace(message[1 : len(message)-1])
	}
	return message
}
