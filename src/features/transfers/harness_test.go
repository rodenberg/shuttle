package transfers

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/memory"
	"shuttle/src/shared/database"
	"shuttle/src/shared/preferences"
)

const (
	testSessionID    = "session"
	testConnectionID = ""
	waitTimeout      = 10 * time.Second
)

// recorder keeps the published events.
type recorder struct {
	mutex  sync.Mutex
	events []string
}

func (recorder *recorder) Publish(name string, _ any) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.events = append(recorder.events, name)
}

func (recorder *recorder) count(name string) int {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	count := 0
	for _, event := range recorder.events {
		if event == name {
			count++
		}
	}
	return count
}

// fakeSessions hands out the memory file system for the remote session.
type fakeSessions struct {
	remote *memory.FileSystem
	target Target
}

func (sessions *fakeSessions) DialForTransfer(ctx context.Context, _ string, _ string) (remote.FileSystem, error) {
	return sessions.remote.Dialer().Dial(ctx, domain.Connection{}, remote.Environment{})
}

func (sessions *fakeSessions) TargetOf(string) (Target, error)          { return sessions.target, nil }
func (sessions *fakeSessions) FolderChanged(string, string)             {}
func (sessions *fakeSessions) AddTransferredBytes(string, int64, int64) {}
func (sessions *fakeSessions) RecentLog(string, int) []domain.LogLine {
	return []domain.LogLine{{Text: "last line"}}
}

// scriptedPrompter answers prompts with a fixed answer and counts them.
type scriptedPrompter struct {
	mutex  sync.Mutex
	answer domain.PromptAnswer
	asked  []domain.Prompt
}

func (prompter *scriptedPrompter) Ask(_ context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	prompter.asked = append(prompter.asked, prompt)
	return prompter.answer, nil
}

func (prompter *scriptedPrompter) count() int {
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	return len(prompter.asked)
}

type notification struct{ kind, title string }

type fakeNotifier struct {
	mutex sync.Mutex
	sent  []notification
}

func (notifier *fakeNotifier) Notify(kind string, title string, _ string, _ string) {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	notifier.sent = append(notifier.sent, notification{kind, title})
}

type harness struct {
	service  *Service
	remote   *memory.FileSystem
	settings preferences.Memory
	prompter *scriptedPrompter
	events   *recorder
	notifier *fakeNotifier
	local    string
}

// newHarness starts an engine between a temporary folder and a memory server.
func newHarness(t *testing.T, settings map[string]string) *harness {
	t.Helper()
	connection, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	h := newHarnessOn(t, connection, memory.New(), settings)
	h.start(t)
	return h
}

// newHarnessOn builds an engine on a database and a server, not started.
func newHarnessOn(t *testing.T, connection *sql.DB, server *memory.FileSystem, settings map[string]string) *harness {
	t.Helper()
	store := preferences.Memory{keyRetryDelaySeconds: "0"}
	for key, value := range settings {
		store[key] = value
	}
	h := &harness{remote: server, settings: store, prompter: &scriptedPrompter{answer: domain.PromptAnswer{Choice: domain.ConflictOverwrite}}, events: &recorder{}, notifier: &fakeNotifier{}, local: t.TempDir()}
	h.service = NewService(Dependencies{
		Database:  connection,
		Sessions:  &fakeSessions{remote: server, target: Target{ConnectionName: "server"}},
		Prompts:   h.prompter,
		Settings:  store,
		Publisher: h.events,
		Notifier:  h.notifier,
	})
	return h
}

func (h *harness) start(t *testing.T) {
	t.Helper()
	if err := h.service.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.service.Shutdown)
}

// writeLocal creates a local file under the harness folder.
func (h *harness) writeLocal(t *testing.T, relative string, content string) string {
	t.Helper()
	path := filepath.Join(h.local, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// waitFor polls until the condition holds.
func waitFor(t *testing.T, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", description)
}

// transfersOf lists the transfers of the given statuses.
func (h *harness) transfersOf(t *testing.T, statuses ...string) []domain.Transfer {
	t.Helper()
	list, err := h.service.Transfers(domain.TransferFilter{Statuses: statuses})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// settle waits until nothing is queued, active or being planned.
func (h *harness) settle(t *testing.T) {
	t.Helper()
	waitFor(t, "the queue to settle", func() bool {
		h.service.mutex.Lock()
		planning := len(h.service.planning)
		running := len(h.service.running)
		h.service.mutex.Unlock()
		return planning == 0 && running == 0 && len(h.transfersOf(t, domain.TransferQueued, domain.TransferActive)) == 0
	})
}
