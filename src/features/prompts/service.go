// Package prompts lets a backend call ask the user a question and wait for
// the answer: an unknown host key, a certificate, a password, a code or a
// file that exists. One prompt shows at a time in the window; the others
// wait in order.
package prompts

import (
	"context"
	"sync"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/failures"
)

// answerDeadline is how long a prompt waits before the operation fails as
// "no answer".
const answerDeadline = 5 * time.Minute

type waiting struct {
	prompt domain.Prompt
	answer chan domain.PromptAnswer
}

// Service holds the prompts waiting for an answer.
type Service struct {
	publisher eventbus.Publisher
	deadline  time.Duration
	now       func() time.Time

	mutex   sync.Mutex
	pending []*waiting
}

// NewService returns an empty prompt service.
func NewService(publisher eventbus.Publisher) *Service {
	return &Service{publisher: publisher, deadline: answerDeadline, now: time.Now}
}

// Ask publishes the prompt and blocks until it is answered, canceled, or
// the deadline passes.
//
//wails:ignore
func (service *Service) Ask(ctx context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	if prompt.ID == "" {
		prompt.ID = domain.NewIdentifier()
	}
	prompt.AskedAt = service.now()
	prompt.Deadline = prompt.AskedAt.Add(service.deadline)
	if prompt.Details == nil {
		prompt.Details = map[string]string{}
	}
	entry := &waiting{prompt: prompt, answer: make(chan domain.PromptAnswer, 1)}
	service.mutex.Lock()
	service.pending = append(service.pending, entry)
	service.mutex.Unlock()
	service.publisher.Publish(domain.EventPromptRequested, prompt)

	timer := time.NewTimer(service.deadline)
	defer timer.Stop()
	select {
	case answer := <-entry.answer:
		return answer, nil
	case <-ctx.Done():
		service.remove(prompt.ID)
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}, ctx.Err()
	case <-timer.C:
		service.remove(prompt.ID)
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}, failures.New(failures.KindNoAnswer, "Nobody answered the question in time")
	}
}

// Pending returns the prompts waiting, oldest first.
func (service *Service) Pending() []domain.Prompt {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	prompts := make([]domain.Prompt, 0, len(service.pending))
	for _, entry := range service.pending {
		prompts = append(prompts, entry.prompt)
	}
	return prompts
}

// Answer gives the user's answer to a prompt.
func (service *Service) Answer(promptID string, answer domain.PromptAnswer) error {
	service.mutex.Lock()
	var found *waiting
	for _, entry := range service.pending {
		if entry.prompt.ID == promptID {
			found = entry
			break
		}
	}
	service.mutex.Unlock()
	if found == nil {
		return failures.New(failures.KindNotFound, "This question is no longer waiting")
	}
	found.answer <- answer
	service.remove(promptID)
	return nil
}

// CancelSession cancels the prompts of a session that closed.
//
//wails:ignore
func (service *Service) CancelSession(sessionID string) {
	for _, prompt := range service.Pending() {
		if prompt.SessionID == sessionID {
			_ = service.Answer(prompt.ID, domain.PromptAnswer{Choice: domain.ChoiceCancel})
		}
	}
}

func (service *Service) remove(promptID string) {
	service.mutex.Lock()
	removed := false
	for index, entry := range service.pending {
		if entry.prompt.ID == promptID {
			service.pending = append(service.pending[:index], service.pending[index+1:]...)
			removed = true
			break
		}
	}
	service.mutex.Unlock()
	if removed {
		service.publisher.Publish(domain.EventPromptResolved, domain.PromptResolvedEvent{PromptID: promptID})
	}
}
