package sessions

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/memory"
	"shuttle/src/shared/database"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/preferences"
	"shuttle/src/shared/secrets"
)

const waitTimeout = 5 * time.Second

type fakeConnections struct {
	connections map[string]domain.Connection
	secrets     map[string]string
	plain       []string
}

func (source *fakeConnections) Connection(identifier string) (domain.Connection, error) {
	connection, found := source.connections[identifier]
	if !found {
		return domain.Connection{}, failures.New(failures.KindNotFound, "missing")
	}
	return connection, nil
}

func (source *fakeConnections) SecretOf(identifier string, name string) (string, bool) {
	value, found := source.secrets[identifier+"."+name]
	return value, found
}

func (source *fakeConnections) RememberSecret(identifier string, name string, value string) error {
	source.secrets[identifier+"."+name] = value
	return nil
}

func (source *fakeConnections) MarkConnected(string) {}

func (source *fakeConnections) SetPlainFTP(identifier string) error {
	source.plain = append(source.plain, identifier)
	return nil
}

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

// countingDialer hands out the memory server and counts the dials.
type countingDialer struct {
	mutex  sync.Mutex
	server *memory.FileSystem
	dials  int
	fail   error
	seen   []remote.Environment
	dialed []domain.Connection
}

func (dialer *countingDialer) Dial(ctx context.Context, connection domain.Connection, environment remote.Environment) (remote.FileSystem, error) {
	dialer.mutex.Lock()
	dialer.dials++
	dialer.seen = append(dialer.seen, environment)
	dialer.dialed = append(dialer.dialed, connection)
	failure := dialer.fail
	dialer.mutex.Unlock()
	if failure != nil {
		return nil, failure
	}
	return dialer.server.Dialer().Dial(ctx, connection, environment)
}

type harness struct {
	service     *Service
	server      *memory.FileSystem
	dialer      *countingDialer
	events      *recorder
	connections *fakeConnections
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	connection, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	now := time.Now()
	for _, statement := range []string{
		`INSERT INTO connections (id, name, protocol, authentication, created_at, updated_at) VALUES ('saved', 'prod', 'sftp', 'password', '` + database.FormatTime(now) + `', '` + database.FormatTime(now) + `')`,
	} {
		if _, err := connection.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	server := memory.New()
	server.Put("/home/deploy/readme.txt", []byte("hi"), now)
	h := &harness{
		server: server,
		dialer: &countingDialer{server: server},
		events: &recorder{},
		connections: &fakeConnections{
			connections: map[string]domain.Connection{"saved": {ID: "saved", Name: "prod", Protocol: domain.ProtocolSFTP, Host: "example.com", Authentication: domain.AuthenticationPassword}},
			secrets:     map[string]string{"saved.password": "stored"},
		},
	}
	h.service = NewService(Dependencies{
		Database: connection, Connections: h.connections, Dialer: h.dialer, Prompts: remote.RefusingPrompter{},
		Settings: preferences.Memory{keyKeepAliveSeconds: "0"}, Publisher: h.events, Home: t.TempDir(), StagingDirectory: t.TempDir(),
	})
	t.Cleanup(h.service.Shutdown)
	return h
}

func (h *harness) waitState(t *testing.T, sessionID string, state domain.SessionState) domain.Session {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		session, err := h.service.Session(sessionID)
		if err == nil && session.State == state {
			return session
		}
		time.Sleep(10 * time.Millisecond)
	}
	session, _ := h.service.Session(sessionID)
	t.Fatalf("session is %s, expected %s", session.State, state)
	return session
}

func TestOpenConnectsInTheBackground(t *testing.T) {
	h := newHarness(t)
	session, err := h.service.Open("saved")
	if err != nil {
		t.Fatal(err)
	}
	if session.State != domain.SessionConnecting {
		t.Fatalf("open returned %s", session.State)
	}
	connected := h.waitState(t, session.ID, domain.SessionConnected)
	if connected.RemotePath != "/" || connected.Security != "memory" || connected.ConnectionID != "saved" {
		t.Fatalf("connected session %+v", connected)
	}
	if h.events.count(domain.EventSessionChanged) < 2 {
		t.Fatal("expected session:changed events for connecting and connected")
	}
	if secret, _ := h.dialer.seen[0].Secrets.Secret(domain.SecretPassword); secret != "stored" {
		t.Fatalf("the dialer read %q from the secrets", secret)
	}
}

func TestOpenQuickKeepsTheSecretInMemory(t *testing.T) {
	h := newHarness(t)
	session, err := h.service.OpenQuick(QuickRequest{Address: "sftp://deploy@example.com/home/deploy", Secret: "typed"})
	if err != nil {
		t.Fatal(err)
	}
	connected := h.waitState(t, session.ID, domain.SessionConnected)
	if !connected.Quick || connected.RemotePath != "/home/deploy" {
		t.Fatalf("quick session %+v", connected)
	}
	if secret, _ := h.dialer.seen[0].Secrets.Secret(domain.SecretPassword); secret != "typed" {
		t.Fatalf("secret %q", secret)
	}
	if len(h.connections.secrets) != 1 {
		t.Fatal("a quick secret must not reach the Keychain")
	}
	if _, err := h.service.OpenQuick(QuickRequest{Address: " "}); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("an empty address gave %v", err)
	}
}

func TestOpenQuickS3UsesTheTypedAccessKey(t *testing.T) {
	h := newHarness(t)
	session, err := h.service.OpenQuick(QuickRequest{Address: "s3://data/reports", AccessKeyID: " AKIAEXAMPLE ", Secret: "typed"})
	if err != nil {
		t.Fatal(err)
	}
	h.waitState(t, session.ID, domain.SessionConnected)
	dialed := h.dialer.dialed[0]
	if dialed.Authentication != domain.AuthenticationAccessKey || dialed.S3.AccessKeyID != "AKIAEXAMPLE" || dialed.S3.Bucket != "data" {
		t.Fatalf("dialed %+v with %+v", dialed, dialed.S3)
	}
	if secret, _ := h.dialer.seen[0].Secrets.Secret(domain.SecretSecretAccessKey); secret != "typed" {
		t.Fatalf("secret %q", secret)
	}
	if len(h.connections.secrets) != 1 {
		t.Fatal("a quick secret must not reach the Keychain")
	}
	if _, err := h.service.OpenQuick(QuickRequest{Address: "s3://data", Secret: "typed"}); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("a secret without an access key ID gave %v", err)
	}
	environment, err := h.service.OpenQuick(QuickRequest{Address: "s3://data"})
	if err != nil {
		t.Fatal(err)
	}
	h.waitState(t, environment.ID, domain.SessionConnected)
	if last := h.dialer.dialed[len(h.dialer.dialed)-1]; last.Authentication != domain.AuthenticationEnvironment {
		t.Fatalf("no access key should read the environment, got %q", last.Authentication)
	}
}

func TestQuickS3TabComesBackWithItsAccessKey(t *testing.T) {
	h := newHarness(t)
	quick, err := h.service.OpenQuick(QuickRequest{Address: "data", Protocol: domain.ProtocolS3, AccessKeyID: "AKIAEXAMPLE", Secret: "typed"})
	if err != nil {
		t.Fatal(err)
	}
	h.waitState(t, quick.ID, domain.SessionConnected)
	if err := h.service.SaveTabs(quick.ID); err != nil {
		t.Fatal(err)
	}
	tabs, _ := h.service.SavedTabs()
	if len(tabs) != 1 || tabs[0].QuickAddress != "s3://AKIAEXAMPLE@data" || strings.Contains(tabs[0].QuickAddress, "typed") {
		t.Fatalf("saved tabs %+v", tabs)
	}
	restored, err := h.service.Restore(tabs[0])
	if err != nil || restored.State != domain.SessionDisconnected || restored.Name != "data" {
		t.Fatalf("restored %+v (%v)", restored, err)
	}
}

func TestQuickR2TabComesBackOnItsAccount(t *testing.T) {
	h := newHarness(t)
	quick, err := h.service.OpenQuick(QuickRequest{Address: "https://abc123.r2.cloudflarestorage.com/photos", Protocol: domain.ProtocolS3, AccessKeyID: "r2key", Secret: "typed"})
	if err != nil {
		t.Fatal(err)
	}
	h.waitState(t, quick.ID, domain.SessionConnected)
	if err := h.service.SaveTabs(quick.ID); err != nil {
		t.Fatal(err)
	}
	tabs, _ := h.service.SavedTabs()
	if len(tabs) != 1 || tabs[0].QuickAddress != "r2://r2key@abc123/photos" {
		t.Fatalf("saved tabs %+v", tabs)
	}
	restored, err := h.service.Restore(tabs[0])
	if err != nil || restored.Name != "photos" || restored.Address != "r2://r2key@abc123/photos" {
		t.Fatalf("restored %+v (%v)", restored, err)
	}
}

func TestQuickR2NeedsAnAccount(t *testing.T) {
	h := newHarness(t)
	if _, err := h.service.OpenQuick(QuickRequest{Address: "r2://", Protocol: domain.ProtocolS3}); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("got %v", err)
	}
}

func TestSnapshotRevisionsGrow(t *testing.T) {
	h := newHarness(t)
	opened, _ := h.service.Open("saved")
	connected := h.waitState(t, opened.ID, domain.SessionConnected)
	if connected.Revision <= opened.Revision {
		t.Fatalf("revision %d after %d", connected.Revision, opened.Revision)
	}
}

func TestFailedDialMarksTheSessionFailed(t *testing.T) {
	h := newHarness(t)
	h.dialer.fail = failures.New(failures.KindAuthenticationFailed, "The server refused the password")
	session, _ := h.service.Open("saved")
	failed := h.waitState(t, session.ID, domain.SessionFailed)
	if failed.FailureKind != string(failures.KindAuthenticationFailed) || failed.FailureMessage != "The server refused the password" {
		t.Fatalf("failed session %+v", failed)
	}
	if h.dialer.dials != 1 {
		t.Fatalf("a permanent failure was retried: %d dials", h.dialer.dials)
	}
}

func TestListUsesTheCache(t *testing.T) {
	h := newHarness(t)
	session, _ := h.service.Open("saved")
	h.waitState(t, session.ID, domain.SessionConnected)
	first, err := h.service.List(ListRequest{SessionID: session.ID, Path: "/home/deploy"})
	if err != nil || len(first.Entries) != 1 {
		t.Fatalf("first listing %+v (%v)", first, err)
	}
	h.server.Put("/home/deploy/new.txt", []byte("x"), time.Now())
	cached, _ := h.service.List(ListRequest{SessionID: session.ID, Path: "/home/deploy"})
	if len(cached.Entries) != 1 {
		t.Fatal("the second listing should come from the cache")
	}
	fresh, _ := h.service.List(ListRequest{SessionID: session.ID, Path: "/home/deploy", Fresh: true})
	if len(fresh.Entries) != 2 {
		t.Fatal("a fresh listing skips the cache")
	}
}

func TestListRetriesAfterAConnectionLoss(t *testing.T) {
	h := newHarness(t)
	reconnectDelays = []time.Duration{time.Millisecond}
	session, _ := h.service.Open("saved")
	h.waitState(t, session.ID, domain.SessionConnected)
	live, _ := h.service.find(session.ID)
	broken := &failingFileSystem{FileSystem: live.fileSystem}
	live.mutex.Lock()
	live.fileSystem = broken
	live.mutex.Unlock()
	listing, err := h.service.List(ListRequest{SessionID: session.ID, Path: "/home/deploy", Fresh: true})
	if err != nil || len(listing.Entries) != 1 {
		t.Fatalf("listing after a reconnection gave %+v, %v", listing, err)
	}
	if h.dialer.dials != 2 {
		t.Fatalf("%d dials, expected a reconnection", h.dialer.dials)
	}
}

// failingFileSystem drops the connection on every listing.
type failingFileSystem struct {
	remote.FileSystem
}

func (*failingFileSystem) List(context.Context, string, string) (domain.Listing, error) {
	return domain.Listing{}, failures.New(failures.KindConnectionLost, "dropped")
}

func TestOperationsRefreshTheirFolder(t *testing.T) {
	h := newHarness(t)
	session, _ := h.service.Open("saved")
	h.waitState(t, session.ID, domain.SessionConnected)
	if err := h.service.MakeFolder(session.ID, "/home/deploy/new"); err != nil {
		t.Fatal(err)
	}
	if err := h.service.MakeFolder(session.ID, "/home/deploy/new"); !failures.Is(err, failures.KindConflict) {
		t.Fatalf("making an existing folder gave %v", err)
	}
	if err := h.service.Rename(session.ID, "/home/deploy/readme.txt", "/home/deploy/README.md"); err != nil {
		t.Fatal(err)
	}
	if h.events.count(domain.EventListingChanged) < 2 {
		t.Fatal("operations must publish listing:changed")
	}
	copyPath, err := h.service.Duplicate(session.ID, "/home/deploy/README.md")
	if err != nil || copyPath != "/home/deploy/README copy.md" {
		t.Fatalf("duplicate gave %q, %v", copyPath, err)
	}
	second, _ := h.service.Duplicate(session.ID, "/home/deploy/README.md")
	if second != "/home/deploy/README copy 2.md" {
		t.Fatalf("second duplicate %q", second)
	}
}

func TestDeleteRunsInTheBackgroundWithProgress(t *testing.T) {
	h := newHarness(t)
	h.server.Put("/home/deploy/tree/a/b.txt", []byte("x"), time.Now())
	session, _ := h.service.Open("saved")
	h.waitState(t, session.ID, domain.SessionConnected)
	count, err := h.service.CountEntries(session.ID, []Target{{Path: "/home/deploy/tree", IsFolder: true}}, 0)
	if err != nil || count != 3 {
		t.Fatalf("count %d, %v", count, err)
	}
	if _, err := h.service.Delete(session.ID, []Target{{Path: "/home/deploy/tree", IsFolder: true}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if _, err := h.server.Stat(context.Background(), "/home/deploy/tree"); err != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := h.server.Stat(context.Background(), "/home/deploy/tree"); err == nil {
		t.Fatal("the tree was not deleted")
	}
	if h.events.count(domain.EventOperationProgress) < 2 {
		t.Fatal("expected operation:progress events")
	}
}

func TestLocalSession(t *testing.T) {
	h := newHarness(t)
	folder := t.TempDir()
	if err := h.service.MakeFolder(LocalSessionID, filepath.Join(folder, "made")); err != nil {
		t.Fatal(err)
	}
	listing, err := h.service.List(ListRequest{SessionID: LocalSessionID, Path: folder})
	if err != nil || len(listing.Entries) != 1 || listing.Entries[0].Name != "made" {
		t.Fatalf("local listing %+v, %v", listing, err)
	}
	if nearest := h.service.LocalExists(filepath.Join(folder, "gone", "deeper")); nearest != folder {
		t.Fatalf("nearest existing folder %q", nearest)
	}
}

func TestSavedTabsRoundTrip(t *testing.T) {
	h := newHarness(t)
	saved, _ := h.service.Open("saved")
	quick, _ := h.service.OpenQuick(QuickRequest{Address: "user@quick.example", Secret: "typed"})
	h.waitState(t, quick.ID, domain.SessionConnected)
	if err := h.service.SetPaths(saved.ID, "/Users/me", "/var/www", true); err != nil {
		t.Fatal(err)
	}
	if err := h.service.SaveTabs(quick.ID); err != nil {
		t.Fatal(err)
	}
	tabs, err := h.service.SavedTabs()
	if err != nil || len(tabs) != 2 {
		t.Fatalf("tabs %+v (%v)", tabs, err)
	}
	if tabs[0].ConnectionID != "saved" || tabs[0].RemotePath != "/var/www" || !tabs[0].LocalHidden || tabs[0].Selected {
		t.Fatalf("first tab %+v", tabs[0])
	}
	if !tabs[1].Selected || tabs[1].QuickAddress != "sftp://user@quick.example" || strings.Contains(tabs[1].QuickAddress, "typed") {
		t.Fatalf("quick tab %+v", tabs[1])
	}
	restored, err := h.service.Restore(tabs[0])
	if err != nil || restored.State != domain.SessionDisconnected || restored.RemotePath != "/var/www" {
		t.Fatalf("restored %+v (%v)", restored, err)
	}
	if err := h.service.SetPreferences(Preferences{RestoreTabs: false, SizeUnits: "binary"}); err != nil {
		t.Fatal(err)
	}
	if tabs, _ := h.service.SavedTabs(); len(tabs) != 0 {
		t.Fatal("restoring is off")
	}
	if h.service.Preferences().SizeUnits != "binary" {
		t.Fatal("size units did not persist")
	}
}

func TestHistory(t *testing.T) {
	h := newHarness(t)
	session, _ := h.service.Open("saved")
	h.waitState(t, session.ID, domain.SessionConnected)
	h.service.AddTransferredBytes(session.ID, 100, 50)
	if err := h.service.Close(session.ID); err != nil {
		t.Fatal(err)
	}
	quick, _ := h.service.OpenQuick(QuickRequest{Address: "quick.example"})
	h.waitState(t, quick.ID, domain.SessionConnected)
	history, err := h.service.History()
	if err != nil || len(history.Sessions) != 2 || len(history.Quick) != 1 {
		t.Fatalf("history %+v (%v)", history, err)
	}
	for _, entry := range history.Sessions {
		if entry.ConnectionID == "saved" && (entry.BytesUploaded != 100 || entry.BytesDownloaded != 50 || entry.DisconnectedAt.IsZero()) {
			t.Fatalf("saved entry %+v", entry)
		}
	}
}

func TestMaskSecrets(t *testing.T) {
	tests := map[string]string{
		"PASS hunter2": "PASS ****",
		"pass hunter2": "pass ****",
		"GET https://b.s3.amazonaws.com/k?X-Amz-Signature=abc123&X-Amz-Date=1": "GET https://b.s3.amazonaws.com/k?X-Amz-Signature=****&X-Amz-Date=1",
		"USER deploy": "USER deploy",
	}
	for text, expected := range tests {
		if got := MaskSecrets(text); got != expected {
			t.Errorf("%q gave %q", text, got)
		}
	}
}

type answeringPrompter struct{ asked int }

func (prompter *answeringPrompter) Ask(context.Context, domain.Prompt) (domain.PromptAnswer, error) {
	prompter.asked++
	return domain.PromptAnswer{Choice: domain.ChoiceConnectOnce}, nil
}

func TestPrompterRemembersAcceptedKeys(t *testing.T) {
	user := &answeringPrompter{}
	accepted := newAcceptedKeys()
	foreground := &sessionPrompter{prompter: user, accepted: accepted, sessionID: "s"}
	background := &sessionPrompter{prompter: user, accepted: accepted, sessionID: "s", background: true}
	hostKey := domain.Prompt{Kind: domain.PromptHostKey, Details: map[string]string{"fingerprintSha256": "SHA256:abc"}}
	if answer, _ := background.Ask(context.Background(), hostKey); answer.Choice != domain.ChoiceCancel {
		t.Fatal("a background connection must not accept an unknown key")
	}
	if answer, _ := foreground.Ask(context.Background(), hostKey); answer.Choice != domain.ChoiceConnectOnce || user.asked != 1 {
		t.Fatal("the user answers the first time")
	}
	if answer, _ := background.Ask(context.Background(), hostKey); answer.Choice != domain.ChoiceConnectOnce || user.asked != 1 {
		t.Fatal("the accepted key is answered without asking again")
	}
	code := domain.Prompt{Kind: domain.PromptCode}
	if _, _ = background.Ask(context.Background(), code); user.asked != 2 {
		t.Fatal("codes always reach the user")
	}
}

func TestDialForTransferUsesSessionSecretsAfterClose(t *testing.T) {
	h := newHarness(t)
	quick, _ := h.service.OpenQuick(QuickRequest{Address: "quick.example", Secret: "typed"})
	h.waitState(t, quick.ID, domain.SessionConnected)
	if err := h.service.Close(quick.ID); err != nil {
		t.Fatal(err)
	}
	fileSystem, err := h.service.DialForTransfer(context.Background(), quick.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	fileSystem.Close()
	last := h.dialer.seen[len(h.dialer.seen)-1]
	if secret, _ := last.Secrets.Secret(domain.SecretPassword); secret != "typed" {
		t.Fatalf("transfer dial read %q", secret)
	}
	if _, err := h.service.DialForTransfer(context.Background(), "unknown", ""); err == nil {
		t.Fatal("an unknown quick session cannot be dialed")
	}
}

func TestConnectionTest(t *testing.T) {
	h := newHarness(t)
	result := h.service.Test(context.Background(), domain.Connection{Name: "x", Protocol: domain.ProtocolSFTP, Host: "h", RemoteStartPath: "/home/deploy"}, map[string]string{})
	if result.Level != "success" {
		t.Fatalf("result %+v", result)
	}
	labels := []string{}
	for _, check := range result.Checks {
		labels = append(labels, check.Label)
	}
	if strings.Join(labels, ",") != "Connect,Security,Start folder,Write" {
		t.Fatalf("checks %v", labels)
	}
	if _, err := h.server.Stat(context.Background(), "/home/deploy/"+testFileName); err == nil {
		t.Fatal("the test file was left behind")
	}
	h.dialer.fail = errors.New("refused")
	if failed := h.service.Test(context.Background(), domain.Connection{Name: "x", Protocol: domain.ProtocolSFTP, Host: "h"}, nil); failed.Level != "error" {
		t.Fatalf("failed result %+v", failed)
	}
}

func TestProxySettingsReachTheDialer(t *testing.T) {
	h := newHarness(t)
	h.service.dependencies.Secrets = secrets.NewMemoryStore()
	if err := h.service.SetProxyPassword("pass"); err != nil || !h.service.HasProxyPassword() {
		t.Fatalf("proxy password %v", err)
	}
	values := h.service.Preferences()
	if h.service.proxyDialer(values) != nil {
		t.Fatal("no proxy means a direct connection")
	}
	values.Proxy = Proxy{Kind: "socks5", Host: "127.0.0.1", Port: 1080, User: "user"}
	if err := h.service.SetPreferences(values); err != nil {
		t.Fatal(err)
	}
	session, _ := h.service.Open("saved")
	h.waitState(t, session.ID, domain.SessionConnected)
	if h.dialer.seen[0].DialContext == nil {
		t.Fatal("the proxy dialer did not reach the adapter")
	}
	if err := h.service.SetProxyPassword(""); err != nil || h.service.HasProxyPassword() {
		t.Fatal("an empty password removes it")
	}
}
