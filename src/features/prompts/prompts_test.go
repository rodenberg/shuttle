package prompts

import (
	"context"
	"sync"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

type recorder struct {
	mutex  sync.Mutex
	events []string
}

func (recorder *recorder) Publish(name string, _ any) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.events = append(recorder.events, name)
}

func waitPending(t *testing.T, service *Service, count int) []domain.Prompt {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if pending := service.Pending(); len(pending) == count {
			return pending
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("expected %d pending prompts", count)
	return nil
}

func TestAskWaitsForTheAnswer(t *testing.T) {
	events := &recorder{}
	service := NewService(events)
	result := make(chan domain.PromptAnswer)
	go func() {
		answer, _ := service.Ask(context.Background(), domain.Prompt{Kind: domain.PromptHostKey})
		result <- answer
	}()
	pending := waitPending(t, service, 1)
	if err := service.Answer(pending[0].ID, domain.PromptAnswer{Choice: domain.ChoiceTrust}); err != nil {
		t.Fatal(err)
	}
	if answer := <-result; answer.Choice != domain.ChoiceTrust {
		t.Fatalf("answer %+v", answer)
	}
	if len(service.Pending()) != 0 {
		t.Fatal("the answered prompt is still pending")
	}
	events.mutex.Lock()
	defer events.mutex.Unlock()
	if len(events.events) != 2 || events.events[0] != domain.EventPromptRequested || events.events[1] != domain.EventPromptResolved {
		t.Fatalf("events %v", events.events)
	}
}

func TestAskFailsAfterTheDeadline(t *testing.T) {
	service := NewService(&recorder{})
	service.deadline = 20 * time.Millisecond
	_, err := service.Ask(context.Background(), domain.Prompt{Kind: domain.PromptCode})
	if !failures.Is(err, failures.KindNoAnswer) {
		t.Fatalf("got %v", err)
	}
	if len(service.Pending()) != 0 {
		t.Fatal("an expired prompt stays pending")
	}
}

func TestAskStopsWithTheContext(t *testing.T) {
	service := NewService(&recorder{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() {
		_, err := service.Ask(ctx, domain.Prompt{Kind: domain.PromptSecret})
		done <- err
	}()
	waitPending(t, service, 1)
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a canceled prompt returns an error")
	}
	if len(service.Pending()) != 0 {
		t.Fatal("a canceled prompt stays pending")
	}
}

func TestPendingKeepsOrderAndCancelSession(t *testing.T) {
	service := NewService(&recorder{})
	answers := make(chan string, 2)
	for _, session := range []string{"first", "second"} {
		go func() {
			answer, _ := service.Ask(context.Background(), domain.Prompt{SessionID: session, Title: session})
			answers <- session + ":" + answer.Choice
		}()
		waitPending(t, service, map[string]int{"first": 1, "second": 2}[session])
	}
	pending := service.Pending()
	if pending[0].Title != "first" || pending[1].Title != "second" {
		t.Fatalf("order %v", pending)
	}
	service.CancelSession("first")
	if got := <-answers; got != "first:cancel" {
		t.Fatalf("canceled %s", got)
	}
	if remaining := service.Pending(); len(remaining) != 1 || remaining[0].SessionID != "second" {
		t.Fatalf("remaining %v", remaining)
	}
	if err := service.Answer("unknown", domain.PromptAnswer{}); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("answering an unknown prompt gave %v", err)
	}
}
