// Package prompts is the broker between git's questions and the window. Git
// and ssh run the Slophaus binary as their askpass program; it sends the
// question over the helper channel, the window shows a prompt, and the
// answer goes back to git (F-AUTH, section 10.5).
package prompts

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"slophaus/src/domain"
	"slophaus/src/shared/eventbus"
	"slophaus/src/shared/failures"
	"slophaus/src/shared/helperchannel"
)

// Helper roles of the binary.
const (
	HelperAskpass = "askpass"
)

// answerTimeout ends a prompt nobody answers.
const answerTimeout = 5 * time.Minute

var (
	usernamePattern   = regexp.MustCompile(`(?i)^Username for '([^']*)'`)
	passwordPattern   = regexp.MustCompile(`(?i)^Password for '([^']*)'`)
	passphrasePattern = regexp.MustCompile(`(?i)passphrase for (?:key )?'?([^':]*)'?`)
	hostKeyPattern    = regexp.MustCompile(`(?i)continue connecting|authenticity of host`)
	hostPattern       = regexp.MustCompile(`host '([^']*)'`)
)

// Classify reads what kind of question git or ssh asked.
func Classify(question string) domain.Prompt {
	question = strings.TrimSpace(question)
	prompt := domain.Prompt{Question: question, Kind: domain.PromptPassword, Secret: true}
	switch {
	case hostKeyPattern.MatchString(question):
		prompt.Kind = domain.PromptHostKey
		prompt.Secret = false
		if match := hostPattern.FindStringSubmatch(question); match != nil {
			prompt.Host = match[1]
		}
	case usernamePattern.MatchString(question):
		prompt.Kind = domain.PromptUsername
		prompt.Secret = false
		prompt.Host = usernamePattern.FindStringSubmatch(question)[1]
	case passwordPattern.MatchString(question):
		address := passwordPattern.FindStringSubmatch(question)[1]
		prompt.Host = address
		if scheme, rest, found := strings.Cut(address, "://"); found {
			if user, host, hasUser := strings.Cut(rest, "@"); hasUser {
				prompt.Username = user
				prompt.Host = scheme + "://" + host
			}
		}
	case passphrasePattern.MatchString(question):
		prompt.Kind = domain.PromptPassphrase
		prompt.Host = passphrasePattern.FindStringSubmatch(question)[1]
	}
	return prompt
}

// Broker holds the open prompts.
type Broker struct {
	publisher eventbus.Publisher
	server    *helperchannel.Server

	mutex   sync.Mutex
	pending map[string]pendingPrompt
}

type pendingPrompt struct {
	prompt  domain.Prompt
	answers chan domain.PromptAnswer
}

// NewBroker returns a broker publishing prompts on the bus.
func NewBroker(publisher eventbus.Publisher) *Broker {
	return &Broker{publisher: publisher, pending: map[string]pendingPrompt{}}
}

// Listen opens the helper channel in the directory.
func (broker *Broker) Listen(directory string) error {
	server, err := helperchannel.Listen(directory, broker.handle)
	if err != nil {
		return err
	}
	broker.server = server
	return nil
}

// Close closes the helper channel.
func (broker *Broker) Close() {
	if broker.server != nil {
		broker.server.Close()
	}
}

// Environment returns the variables that make git and ssh ask through the
// window. Without a channel git fails instead of waiting for a terminal.
func (broker *Broker) Environment() []string {
	if broker.server == nil {
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil
	}
	return append(broker.server.Environment(),
		"GIT_ASKPASS="+executable,
		"SSH_ASKPASS="+executable,
		"SSH_ASKPASS_REQUIRE=force",
		"DISPLAY=:0",
		helperchannel.HelperVariable+"="+HelperAskpass,
	)
}

func (broker *Broker) handle(ctx context.Context, request helperchannel.Request) helperchannel.Response {
	if request.Kind != HelperAskpass {
		return helperchannel.Response{Error: "unknown request " + request.Kind}
	}
	prompt := Classify(request.Argument)
	answer, err := broker.Ask(ctx, prompt)
	if err != nil {
		return helperchannel.Response{Cancelled: true}
	}
	return helperchannel.Response{Value: answer.Value, Cancelled: answer.Cancelled}
}

// Ask shows a prompt in the window and waits for the answer.
func (broker *Broker) Ask(ctx context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	prompt.ID = uuid.NewString()
	pending := pendingPrompt{prompt: prompt, answers: make(chan domain.PromptAnswer, 1)}
	broker.mutex.Lock()
	broker.pending[prompt.ID] = pending
	broker.mutex.Unlock()
	defer func() {
		broker.mutex.Lock()
		delete(broker.pending, prompt.ID)
		broker.mutex.Unlock()
		broker.publisher.Publish(domain.EventPromptClosed, domain.PromptClosedEvent{PromptID: prompt.ID})
	}()
	broker.publisher.Publish(domain.EventPromptRequested, domain.PromptRequestedEvent{Prompt: prompt})
	timer := time.NewTimer(answerTimeout)
	defer timer.Stop()
	select {
	case answer := <-pending.answers:
		return answer, nil
	case <-ctx.Done():
		return domain.PromptAnswer{Cancelled: true}, ctx.Err()
	case <-timer.C:
		return domain.PromptAnswer{Cancelled: true}, fmt.Errorf("nobody answered %q", prompt.Question)
	}
}

// Service lets the window answer prompts.
type Service struct {
	broker *Broker
}

// NewService returns the prompt service.
func NewService(broker *Broker) *Service {
	return &Service{broker: broker}
}

// Pending returns the open prompts, for a window that loads while one waits.
func (service *Service) Pending() []domain.Prompt {
	service.broker.mutex.Lock()
	defer service.broker.mutex.Unlock()
	prompts := []domain.Prompt{}
	for _, pending := range service.broker.pending {
		prompts = append(prompts, pending.prompt)
	}
	return prompts
}

// Answer answers an open prompt.
func (service *Service) Answer(promptID string, answer domain.PromptAnswer) error {
	service.broker.mutex.Lock()
	pending, found := service.broker.pending[promptID]
	service.broker.mutex.Unlock()
	if !found {
		return failures.New(failures.KindNotFound, "this question was already answered or has expired")
	}
	select {
	case pending.answers <- answer:
	default:
	}
	return nil
}

// Cancel refuses to answer an open prompt; the git command fails.
func (service *Service) Cancel(promptID string) error {
	return service.Answer(promptID, domain.PromptAnswer{Cancelled: true})
}

// RunAskpass is the askpass helper: it asks the running application and
// prints the answer for git or ssh. It returns the exit code.
func RunAskpass(arguments []string) int {
	question := strings.Join(arguments, " ")
	response, err := helperchannel.Ask(HelperAskpass, question, nil, answerTimeout+time.Minute)
	if err != nil || response.Cancelled {
		return 1
	}
	fmt.Println(response.Value)
	return 0
}
