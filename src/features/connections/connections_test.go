package connections

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/secrets"
)

type recorder struct{ events []string }

func (recorder *recorder) Publish(name string, _ any) {
	recorder.events = append(recorder.events, name)
}

type listener struct{ deleted []string }

func (listener *listener) ConnectionDeleted(identifier string) {
	listener.deleted = append(listener.deleted, identifier)
}

type fakeTester struct{ received map[string]string }

func (tester *fakeTester) Test(_ context.Context, _ domain.Connection, typed map[string]string) TestResult {
	tester.received = typed
	return TestResult{Level: "success"}
}

func newService(t *testing.T) (*Service, *secrets.MemoryStore, *recorder) {
	t.Helper()
	connection, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	store := secrets.NewMemoryStore()
	events := &recorder{}
	return NewService(NewRepository(connection), NewCertificates(connection), store, events, t.TempDir()), store, events
}

func sftpConnection(name string) domain.Connection {
	return domain.Connection{Name: name, Protocol: domain.ProtocolSFTP, Host: "example.com", User: "deploy", Authentication: domain.AuthenticationPassword}
}

func TestParseAddress(t *testing.T) {
	tests := []struct {
		text     string
		expected QuickTarget
	}{
		{"deploy@example.com", QuickTarget{Protocol: domain.ProtocolSFTP, Host: "example.com", User: "deploy"}},
		{"example.com:2222", QuickTarget{Protocol: domain.ProtocolSFTP, Host: "example.com", Port: 2222}},
		{"sftp://deploy@example.com:2222/var/www", QuickTarget{Protocol: domain.ProtocolSFTP, Host: "example.com", Port: 2222, User: "deploy", Path: "/var/www", Recognized: true}},
		{"ftp://ftp.example.com", QuickTarget{Protocol: domain.ProtocolFTP, Host: "ftp.example.com", Encryption: domain.FTPEncryptionExplicit, Recognized: true}},
		{"ftps://user@ftp.example.com", QuickTarget{Protocol: domain.ProtocolFTP, Host: "ftp.example.com", User: "user", Encryption: domain.FTPEncryptionImplicit, Recognized: true}},
		{"s3://bucket/prefix/", QuickTarget{Protocol: domain.ProtocolS3, Bucket: "bucket", Path: "/prefix", Recognized: true}},
		{"[::1]:22", QuickTarget{Protocol: domain.ProtocolSFTP, Host: "::1", Port: 22}},
		{"prod-alias", QuickTarget{Protocol: domain.ProtocolSFTP, Host: "prod-alias"}},
		{"  ", QuickTarget{Protocol: domain.ProtocolSFTP}},
	}
	for _, test := range tests {
		if got := ParseAddress(test.text, domain.ProtocolSFTP); got != test.expected {
			t.Errorf("%q gave %+v, expected %+v", test.text, got, test.expected)
		}
	}
}

func TestParseAddressWithS3Chosen(t *testing.T) {
	tests := []struct {
		text     string
		expected QuickTarget
	}{
		{"entsys-private", QuickTarget{Protocol: domain.ProtocolS3, Bucket: "entsys-private"}},
		{"data/reports/2026/", QuickTarget{Protocol: domain.ProtocolS3, Bucket: "data", Path: "/reports/2026"}},
		{"AKIAEXAMPLE@data", QuickTarget{Protocol: domain.ProtocolS3, Bucket: "data", User: "AKIAEXAMPLE"}},
		{"s3://AKIAEXAMPLE@", QuickTarget{Protocol: domain.ProtocolS3, User: "AKIAEXAMPLE", Recognized: true}},
		{"sftp://host", QuickTarget{Protocol: domain.ProtocolSFTP, Host: "host", Recognized: true}},
	}
	for _, test := range tests {
		if got := ParseAddress(test.text, domain.ProtocolS3); got != test.expected {
			t.Errorf("%q gave %+v, expected %+v", test.text, got, test.expected)
		}
	}
}

func TestQuickS3ConnectionNamesAndAddresses(t *testing.T) {
	keyed := QuickConnection(ParseAddress("s3://AKIAEXAMPLE@data/reports", domain.ProtocolSFTP))
	if keyed.Authentication != domain.AuthenticationAccessKey || keyed.S3.AccessKeyID != "AKIAEXAMPLE" || keyed.User != "" {
		t.Errorf("keyed quick connection %+v %+v", keyed, keyed.S3)
	}
	if keyed.Address() != "s3://AKIAEXAMPLE@data" || keyed.Name != "data" {
		t.Errorf("address %q name %q", keyed.Address(), keyed.Name)
	}
	again := QuickConnection(ParseAddress(keyed.Address(), domain.ProtocolSFTP))
	if again.S3.AccessKeyID != "AKIAEXAMPLE" || again.S3.Bucket != "data" {
		t.Errorf("the address did not read back: %+v", again.S3)
	}
	if name := QuickConnection(ParseAddress("s3://AKIAEXAMPLE@", domain.ProtocolSFTP)).Name; name != "Buckets of AKIAEXAMPLE" {
		t.Errorf("all buckets with a key named %q", name)
	}
	if name := QuickConnection(ParseAddress("s3://", domain.ProtocolSFTP)).Name; name != "All buckets" {
		t.Errorf("all buckets named %q", name)
	}
}

func TestParseR2Address(t *testing.T) {
	tests := []struct {
		text     string
		fallback domain.Protocol
		want     QuickTarget
	}{
		{"r2://abc123/photos/2026/", domain.ProtocolSFTP, QuickTarget{Protocol: domain.ProtocolS3, Provider: domain.ProviderR2, AccountID: "abc123", Bucket: "photos", Path: "/2026", Recognized: true}},
		{"r2://KEY@abc123.eu/photos", domain.ProtocolSFTP, QuickTarget{Protocol: domain.ProtocolS3, Provider: domain.ProviderR2, User: "KEY", AccountID: "abc123", Endpoint: "https://abc123.eu.r2.cloudflarestorage.com", Bucket: "photos", Recognized: true}},
		{"r2://abc123", domain.ProtocolS3, QuickTarget{Protocol: domain.ProtocolS3, Provider: domain.ProviderR2, AccountID: "abc123", Recognized: true}},
		{"https://abc123.r2.cloudflarestorage.com/photos", domain.ProtocolSFTP, QuickTarget{Protocol: domain.ProtocolS3, Provider: domain.ProviderR2, AccountID: "abc123", Bucket: "photos", Recognized: true}},
		{"https://photos.abc123.r2.cloudflarestorage.com/2026", domain.ProtocolS3, QuickTarget{Protocol: domain.ProtocolS3, Provider: domain.ProviderR2, AccountID: "abc123", Bucket: "photos", Path: "/2026", Recognized: true}},
		{"abc123.r2.cloudflarestorage.com/photos", domain.ProtocolSFTP, QuickTarget{Protocol: domain.ProtocolS3, Provider: domain.ProviderR2, AccountID: "abc123", Bucket: "photos", Recognized: true}},
		{"r2://", domain.ProtocolS3, QuickTarget{Protocol: domain.ProtocolS3, Provider: domain.ProviderR2, Recognized: true}},
	}
	for _, test := range tests {
		if got := ParseAddress(test.text, test.fallback); got != test.want {
			t.Errorf("ParseAddress(%q) = %+v, want %+v", test.text, got, test.want)
		}
	}
	if other := ParseAddress("https://example.com/files", domain.ProtocolSFTP); other.Provider != "" || other.Recognized {
		t.Fatalf("an https address that is not R2 %+v", other)
	}
}

func TestQuickR2ConnectionRoundTrips(t *testing.T) {
	for _, address := range []string{"r2://KEY@abc123/photos", "r2://abc123.eu/photos", "r2://abc123"} {
		connection := QuickConnection(ParseAddress(address, domain.ProtocolS3))
		if err := connection.Validate(); err != nil {
			t.Fatalf("%s: %v", address, err)
		}
		if connection.S3.Provider != domain.ProviderR2 || connection.Address() != address {
			t.Fatalf("%s came back as %q (%+v)", address, connection.Address(), connection.S3)
		}
	}
	if name := QuickConnection(ParseAddress("r2://abc123", domain.ProtocolS3)).Name; name != "R2 buckets of abc123" {
		t.Fatalf("name %q", name)
	}
}

func TestQuickConnection(t *testing.T) {
	ftp := QuickConnection(QuickTarget{Protocol: domain.ProtocolFTP, Host: "ftp.example"})
	if ftp.Authentication != domain.AuthenticationAnonymous || ftp.FTP.Encryption != domain.FTPEncryptionExplicit || ftp.Name != "ftp.example" {
		t.Errorf("ftp quick connection %+v", ftp)
	}
	s3 := QuickConnection(QuickTarget{Protocol: domain.ProtocolS3, Bucket: "data"})
	if s3.S3.Bucket != "data" || s3.Name != "data" || s3.Authentication != domain.AuthenticationEnvironment {
		t.Errorf("s3 quick connection %+v", s3)
	}
	sftp := QuickConnection(QuickTarget{Protocol: domain.ProtocolSFTP, Host: "h", User: "u"})
	if sftp.Name != "u@h" || sftp.Authentication != domain.AuthenticationAgent || sftp.ID == "" {
		t.Errorf("sftp quick connection %+v", sftp)
	}
}

func TestSaveConnectionStoresSecretsOutsideTheDatabase(t *testing.T) {
	service, store, events := newService(t)
	saved, err := service.SaveConnection(sftpConnection("prod"), Secrets{Password: "hunter2"})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.HasSecret {
		t.Fatal("HasSecret should be set")
	}
	if value, _, _ := store.Get(domain.SecretName(saved.ID, domain.SecretPassword)); value != "hunter2" {
		t.Fatalf("the Keychain holds %q", value)
	}
	exported, err := service.ExportData()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(exported, "hunter2") {
		t.Fatal("the export contains the secret")
	}
	var file ExportFile
	if err := json.Unmarshal([]byte(exported), &file); err != nil || len(file.Connections) != 1 || file.Version != exportVersion {
		t.Fatalf("export %s (%v)", exported, err)
	}
	if _, err := service.SaveConnection(saved, Secrets{}); err != nil {
		t.Fatal(err)
	}
	if value, _ := service.Vault().SecretOf(saved.ID, domain.SecretPassword); value != "hunter2" {
		t.Fatal("an empty secret on save must keep the stored one")
	}
	if len(events.events) == 0 || events.events[0] != domain.EventConnectionsChanged {
		t.Fatalf("events %v", events.events)
	}
}

func TestSaveConnectionRefusesDuplicateNames(t *testing.T) {
	service, _, _ := newService(t)
	if _, err := service.SaveConnection(sftpConnection("Prod"), Secrets{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveConnection(sftpConnection("prod"), Secrets{}); !failures.Is(err, failures.KindConflict) {
		t.Fatalf("got %v, expected a conflict", err)
	}
	if _, err := service.SaveConnection(domain.Connection{Protocol: domain.ProtocolSFTP}, Secrets{}); !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("got %v, expected invalid input", err)
	}
}

func TestDeleteConnectionRemovesSecretsAndTellsTheListener(t *testing.T) {
	service, store, _ := newService(t)
	heard := &listener{}
	service.UseDeletionListener(heard)
	saved, _ := service.SaveConnection(sftpConnection("prod"), Secrets{Password: "x", Passphrase: "y"})
	if err := service.DeleteConnection(saved.ID); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Get(domain.SecretName(saved.ID, domain.SecretPassword)); found {
		t.Fatal("the password is still in the Keychain")
	}
	if len(heard.deleted) != 1 || heard.deleted[0] != saved.ID {
		t.Fatalf("listener heard %v", heard.deleted)
	}
	if list, _ := service.Connections(); len(list) != 0 {
		t.Fatal("the connection is still listed")
	}
}

func TestDuplicateConnection(t *testing.T) {
	service, _, _ := newService(t)
	saved, _ := service.SaveConnection(sftpConnection("prod"), Secrets{Password: "x"})
	copied, err := service.DuplicateConnection(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if copied.Name != "prod copy" || copied.ID == saved.ID || !copied.HasSecret {
		t.Fatalf("copy %+v", copied)
	}
	again, _ := service.DuplicateConnection(saved.ID)
	if again.Name != "prod copy (2)" {
		t.Fatalf("second copy named %q", again.Name)
	}
}

func TestMoveConnectionAndFolders(t *testing.T) {
	service, _, _ := newService(t)
	folder, err := service.SaveFolder(domain.Folder{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	first, _ := service.SaveConnection(sftpConnection("a"), Secrets{})
	second, _ := service.SaveConnection(sftpConnection("b"), Secrets{})
	if err := service.MoveConnection(first.ID, folder.ID, 0); err != nil {
		t.Fatal(err)
	}
	if err := service.MoveConnection(second.ID, folder.ID, 0); err != nil {
		t.Fatal(err)
	}
	list, _ := service.Connections()
	positions := map[string]int{}
	for _, connection := range list {
		if connection.FolderID != folder.ID {
			t.Fatalf("%s is not in the folder", connection.Name)
		}
		positions[connection.Name] = connection.Position
	}
	if positions["b"] != 0 || positions["a"] != 1 {
		t.Fatalf("positions %v", positions)
	}
	if err := service.SetFolderCollapsed(folder.ID, true); err != nil {
		t.Fatal(err)
	}
	if existing, _ := service.EnsureFolder("work"); existing.ID != folder.ID {
		t.Fatal("EnsureFolder must match names case-insensitively")
	}
	if err := service.DeleteFolder(folder.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = service.Connections()
	if len(list) != 2 || list[0].FolderID != "" {
		t.Fatal("deleting a folder keeps its connections, outside any folder")
	}
}

func TestTestSettingsUsesStoredSecrets(t *testing.T) {
	service, _, _ := newService(t)
	tester := &fakeTester{}
	service.UseTester(tester)
	saved, _ := service.SaveConnection(sftpConnection("prod"), Secrets{Password: "stored"})
	if _, err := service.TestSettings(saved, Secrets{}); err != nil {
		t.Fatal(err)
	}
	if tester.received[domain.SecretPassword] != "stored" {
		t.Fatalf("tester received %v", tester.received)
	}
	if _, err := service.TestSettings(saved, Secrets{Password: "typed"}); err != nil {
		t.Fatal(err)
	}
	if tester.received[domain.SecretPassword] != "typed" {
		t.Fatal("a typed secret wins over the stored one")
	}
}

func TestCertificates(t *testing.T) {
	service, _, _ := newService(t)
	certificates := service.certificates
	if err := certificates.Trust(domain.TrustedCertificate{Host: "FTP.example", Port: 21, FingerprintSHA256: "ABC", Subject: "CN=ftp"}); err != nil {
		t.Fatal(err)
	}
	if !certificates.IsTrusted("ftp.example", 21, "abc") || certificates.IsTrusted("ftp.example", 990, "abc") {
		t.Fatal("trust is per host and port, case ignored")
	}
	list, _ := service.TrustedCertificates()
	if len(list) != 1 {
		t.Fatalf("listed %v", list)
	}
	if err := service.RemoveTrustedCertificate(list[0].ID); err != nil || certificates.IsTrusted("ftp.example", 21, "abc") {
		t.Fatal("remove did not forget the certificate")
	}
}

func TestForgetAllSecrets(t *testing.T) {
	service, store, _ := newService(t)
	saved, _ := service.SaveConnection(sftpConnection("prod"), Secrets{Password: "x"})
	if err := service.ForgetAllSecrets(); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Get(domain.SecretName(saved.ID, domain.SecretPassword)); found {
		t.Fatal("the secret survived")
	}
}

func TestUniqueName(t *testing.T) {
	if UniqueName("prod", []string{"Prod", "prod (2)"}) != "prod (3)" || UniqueName("new", []string{"prod"}) != "new" {
		t.Fatal("unique names")
	}
}

func TestStarredConnections(t *testing.T) {
	service, _, events := newService(t)
	saved, err := service.SaveConnection(sftpConnection("web"), Secrets{})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Starred {
		t.Fatal("a new connection starts without a star")
	}
	published := len(events.events)
	if err := service.SetStarred(saved.ID, true); err != nil {
		t.Fatal(err)
	}
	if len(events.events) != published+1 {
		t.Fatal("starring publishes a change")
	}

	// The editor may hold a copy from before the star.
	saved.Notes = "edited"
	if updated, err := service.SaveConnection(saved, Secrets{}); err != nil || !updated.Starred || updated.Notes != "edited" {
		t.Fatalf("saving gave %+v (%v), expected the star kept", updated, err)
	}
	if copied, err := service.DuplicateConnection(saved.ID); err != nil || copied.Starred {
		t.Fatalf("the copy has starred %v (%v), expected no star", copied.Starred, err)
	}
	if err := service.SetStarred(saved.ID, false); err != nil {
		t.Fatal(err)
	}
	if current, err := service.Connection(saved.ID); err != nil || current.Starred {
		t.Fatalf("starred is %v (%v) after removing the star", current.Starred, err)
	}
	if err := service.SetStarred("missing", true); failures.KindOf(err) != failures.KindNotFound {
		t.Fatalf("starring a missing connection gave %v", err)
	}

	starred := sftpConnection("starred from the start")
	starred.Starred = true
	if created, err := service.SaveConnection(starred, Secrets{}); err != nil || !created.Starred {
		t.Fatalf("a connection saved with a star lost it (%v)", err)
	}
}
