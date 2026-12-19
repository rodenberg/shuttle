package ftp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"sync"
	"testing"
	"time"

	ftpserver "github.com/fclairamb/ftpserverlib"
	"github.com/spf13/afero"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
)

const (
	testUser     = "bob"
	testPassword = "secret"
	testTimeout  = 10 * time.Second
)

// serverOptions describe the in-process FTP server of a test.
type serverOptions struct {
	// tls is "", "explicit" or "implicit".
	tls          string
	noMachine    bool
	files        afero.Fs
	certificates *tls.Config
}

type testDriver struct {
	files     afero.Fs
	tlsConfig *tls.Config
	settings  *ftpserver.Settings
}

func (driver *testDriver) GetSettings() (*ftpserver.Settings, error) { return driver.settings, nil }
func (driver *testDriver) ClientConnected(ftpserver.ClientContext) (string, error) {
	return "Welcome to the test server", nil
}
func (driver *testDriver) ClientDisconnected(ftpserver.ClientContext) {}
func (driver *testDriver) AuthUser(_ ftpserver.ClientContext, user, password string) (ftpserver.ClientDriver, error) {
	if user == testUser && password == testPassword {
		return driver.files, nil
	}
	return nil, errors.New("bad user or password")
}
func (driver *testDriver) GetTLSConfig() (*tls.Config, error) { return driver.tlsConfig, nil }

// startServer runs an FTP server on localhost for the test and returns its
// port.
func startServer(t *testing.T, options serverOptions) int {
	t.Helper()
	if options.files == nil {
		options.files = afero.NewBasePathFs(afero.NewOsFs(), t.TempDir())
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	settings := &ftpserver.Settings{
		Listener: listener, EnableHASH: true, DisableMLSD: options.noMachine, DisableMLST: options.noMachine,
		IdleTimeout: int(testTimeout / time.Second), ConnectionTimeout: int(testTimeout / time.Second),
		PassiveTransferPortRange: loopbackPorts{},
	}
	var tlsConfig *tls.Config
	switch options.tls {
	case "explicit":
		tlsConfig = options.certificates
		settings.TLSRequired = ftpserver.MandatoryEncryption
		settings.TLSSessionReuse = ftpserver.TLSSessionReuseRequired
	case "implicit":
		tlsConfig = options.certificates
		settings.TLSRequired = ftpserver.ImplicitEncryption
		settings.Listener = tls.NewListener(listener, tlsConfig)
	}
	server := ftpserver.NewFtpServer(&testDriver{files: options.files, tlsConfig: tlsConfig, settings: settings})
	if err := server.Listen(); err != nil {
		t.Fatalf("start the FTP server: %v", err)
	}
	go func() { _ = server.Serve() }()
	t.Cleanup(func() { _ = server.Stop() })
	return port
}

// selfSignedCertificate makes a certificate for 127.0.0.1 that no system
// trusts.
func selfSignedCertificate(t *testing.T) (*tls.Config, *x509.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "shuttle test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, certificate
}

// fakeTrust is a CertificateTrust in memory.
type fakeTrust struct {
	mutex   sync.Mutex
	trusted map[string]bool
	saved   []domain.TrustedCertificate
}

func newFakeTrust(fingerprints ...string) *fakeTrust {
	trust := &fakeTrust{trusted: map[string]bool{}}
	for _, fingerprint := range fingerprints {
		trust.trusted[fingerprint] = true
	}
	return trust
}

func (trust *fakeTrust) IsTrusted(_ string, _ int, fingerprint string) bool {
	trust.mutex.Lock()
	defer trust.mutex.Unlock()
	return trust.trusted[fingerprint]
}

func (trust *fakeTrust) Trust(certificate domain.TrustedCertificate) error {
	trust.mutex.Lock()
	defer trust.mutex.Unlock()
	trust.trusted[certificate.FingerprintSHA256] = true
	trust.saved = append(trust.saved, certificate)
	return nil
}

// fakePrompter answers each prompt kind with a fixed choice and records
// what was asked.
type fakePrompter struct {
	mutex   sync.Mutex
	answers map[string]domain.PromptAnswer
	asked   []domain.Prompt
}

func (prompter *fakePrompter) Ask(_ context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	prompter.asked = append(prompter.asked, prompt)
	answer, found := prompter.answers[prompt.Kind]
	if !found {
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}, nil
	}
	return answer, nil
}

func (prompter *fakePrompter) kinds() []string {
	prompter.mutex.Lock()
	defer prompter.mutex.Unlock()
	kinds := []string{}
	for _, prompt := range prompter.asked {
		kinds = append(kinds, prompt.Kind)
	}
	return kinds
}

// recordingLogger keeps the protocol lines.
type recordingLogger struct {
	mutex sync.Mutex
	lines []string
}

func (logger *recordingLogger) Log(direction string, text string) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.lines = append(logger.lines, direction+" "+text)
}

func (logger *recordingLogger) all() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	return append([]string{}, logger.lines...)
}

func testConnection(port int, encryption string) domain.Connection {
	return domain.Connection{
		Name: "test", Protocol: domain.ProtocolFTP, Host: "127.0.0.1", Port: port, User: testUser,
		Authentication: domain.AuthenticationPassword,
		FTP:            &domain.FTPOptions{Encryption: encryption, Passive: true, Encoding: "utf-8", TrustSystemCertificates: true},
	}
}

func testEnvironment(secrets remote.MemorySecrets, prompter remote.Prompter, trust remote.CertificateTrust) remote.Environment {
	return remote.Environment{
		Secrets: secrets, Prompts: prompter, Certificates: trust, Timeout: testTimeout,
		Interactive: prompter != nil, Log: remote.DiscardLogger{},
	}
}

func dialTest(t *testing.T, connection domain.Connection, environment remote.Environment) (remote.FileSystem, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	fileSystem, err := Dial(ctx, connection, environment)
	if err == nil {
		t.Cleanup(func() { _ = fileSystem.Close() })
	}
	return fileSystem, err
}

func savedPassword() remote.MemorySecrets {
	return remote.MemorySecrets{domain.SecretPassword: testPassword}
}

// passivePortAttempts is how many ports the server may try for a passive
// transfer.
const passivePortAttempts = 10

// loopbackPorts gives the server passive ports free on 127.0.0.1. The
// server listens on every address; on macOS a connection to 127.0.0.1 goes
// to another program's 127.0.0.1 listener of the same port when there is
// one, and test processes running at the same time hold such ports.
type loopbackPorts struct{}

func (loopbackPorts) FetchNext() (int, int, bool) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, 0, false
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port, port, true
}

func (loopbackPorts) NumberAttempts() int { return passivePortAttempts }
