package editing

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/preferences"
)

type fakeTransfers struct {
	mutex    sync.Mutex
	remote   map[string]domain.Entry
	uploads  []string
	contents map[string]string
}

func (fake *fakeTransfers) Download(_ context.Context, _ string, remotePath string, localPath string) (domain.Entry, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if err := os.WriteFile(localPath, []byte(fake.contents[remotePath]), 0o600); err != nil {
		return domain.Entry{}, err
	}
	return fake.remote[remotePath], nil
}

func (fake *fakeTransfers) Upload(_ context.Context, _ string, localPath string, remotePath string) error {
	content, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.uploads = append(fake.uploads, remotePath)
	fake.contents[remotePath] = string(content)
	fake.remote[remotePath] = domain.Entry{Size: int64(len(content)), ModifiedAt: time.Now()}
	return nil
}

func (fake *fakeTransfers) Stat(_ string, remotePath string) (domain.Entry, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	entry, found := fake.remote[remotePath]
	if !found {
		return domain.Entry{}, failures.New(failures.KindNotFound, "missing")
	}
	return entry, nil
}

func (fake *fakeTransfers) SessionName(string) (string, string) { return "connection", "prod" }

func (fake *fakeTransfers) uploaded() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string{}, fake.uploads...)
}

type scriptedPrompter struct {
	mutex   sync.Mutex
	answers []string
	asked   []string
}

func (prompter *scriptedPrompter) Ask(_ context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	prompter.asked = append(prompter.asked, prompt.Kind)
	answer := domain.ChoiceCancel
	if len(prompter.answers) > 0 {
		answer, prompter.answers = prompter.answers[0], prompter.answers[1:]
	}
	return domain.PromptAnswer{Choice: answer}, nil
}

type discard struct{}

func (discard) Publish(string, any) {}

func newService(t *testing.T, settings preferences.Memory, prompter *scriptedPrompter) (*Service, *fakeTransfers) {
	t.Helper()
	connection, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	modified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	transfers := &fakeTransfers{remote: map[string]domain.Entry{"/etc/app.conf": {Size: 5, ModifiedAt: modified}}, contents: map[string]string{"/etc/app.conf": "hello"}}
	settings[keyEditor] = "true"
	service := NewService(connection, settings, discard{}, prompter, transfers, filepath.Join(t.TempDir(), "edits"))
	if err := service.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Shutdown)
	return service, transfers
}

func waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestEditDownloadsAndSaveUploadsWhenAlways(t *testing.T) {
	service, transfers := newService(t, preferences.Memory{keyUploadOnSave: UploadAlways}, &scriptedPrompter{})
	edit, err := service.Edit("session", "/etc/app.conf")
	if err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(edit.LocalPath); string(content) != "hello" {
		t.Fatalf("local copy holds %q", content)
	}
	if len(service.Edits()) != 1 {
		t.Fatal("the edit is not listed")
	}
	if err := os.WriteFile(edit.LocalPath, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return len(transfers.uploaded()) == 1 })
	if transfers.contents["/etc/app.conf"] != "changed" {
		t.Fatalf("uploaded %q", transfers.contents["/etc/app.conf"])
	}
}

func TestAskOnceThenRemember(t *testing.T) {
	prompter := &scriptedPrompter{answers: []string{domain.ChoiceUploadAlways}}
	service, transfers := newService(t, preferences.Memory{}, prompter)
	edit, _ := service.Edit("session", "/etc/app.conf")
	_ = os.WriteFile(edit.LocalPath, []byte("one"), 0o600)
	waitUntil(t, func() bool { return len(transfers.uploaded()) == 1 })
	_ = os.WriteFile(edit.LocalPath, []byte("two"), 0o600)
	waitUntil(t, func() bool { return len(transfers.uploaded()) == 2 })
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	if len(prompter.asked) != 1 || prompter.asked[0] != domain.PromptUploadOnSave {
		t.Fatalf("asked %v, expected one upload-on-save question", prompter.asked)
	}
}

func TestRemoteChangedOffersACopy(t *testing.T) {
	prompter := &scriptedPrompter{answers: []string{domain.ChoiceKeepMineAsCopy}}
	service, transfers := newService(t, preferences.Memory{keyUploadOnSave: UploadAlways}, prompter)
	edit, _ := service.Edit("session", "/etc/app.conf")
	transfers.mutex.Lock()
	transfers.remote["/etc/app.conf"] = domain.Entry{Size: 99, ModifiedAt: time.Now()}
	transfers.mutex.Unlock()
	if err := os.WriteFile(edit.LocalPath, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return len(transfers.uploaded()) == 1 })
	if uploaded := transfers.uploaded(); uploaded[0] != "/etc/app (2).conf" {
		t.Fatalf("uploaded to %v", uploaded)
	}
}

func TestStopRemovesTheCopy(t *testing.T) {
	service, _ := newService(t, preferences.Memory{keyUploadOnSave: UploadNever}, &scriptedPrompter{})
	edit, _ := service.Edit("session", "/etc/app.conf")
	service.StopSession("session")
	if _, err := os.Stat(edit.LocalPath); !os.IsNotExist(err) {
		t.Fatal("the local copy was not removed")
	}
	if len(service.Edits()) != 0 {
		t.Fatal("the edit is still listed")
	}
}

func TestPreferences(t *testing.T) {
	service, _ := newService(t, preferences.Memory{}, &scriptedPrompter{})
	if err := service.SetPreferences(Preferences{Editor: " /Applications/Zed.app ", UploadOnSave: "bogus"}); err != nil {
		t.Fatal(err)
	}
	if values := service.Preferences(); values.Editor != "/Applications/Zed.app" || values.UploadOnSave != UploadAsk {
		t.Fatalf("preferences %+v", values)
	}
}
