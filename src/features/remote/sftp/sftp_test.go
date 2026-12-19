package sftp

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/remotetest"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/sshconfiguration"
)

func TestConformance(t *testing.T) {
	server := startServer(t, serverOptions{password: testPassword})
	home := t.TempDir()
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		environment := testEnvironment(t, home, trustingPrompter(), remote.MemorySecrets{domain.SecretPassword: testPassword})
		fileSystem := dial(t, server.connection(), environment)
		root := filepath.Join(server.root, strings.ReplaceAll(t.Name(), "/", "_"))
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatal(err)
		}
		return fileSystem, root
	}, remotetest.Options{})
}

func TestUnknownHostKeyPrompt(t *testing.T) {
	server := startServer(t, serverOptions{password: testPassword})
	knownHostsFile := func(home string) string { return filepath.Join(home, ".ssh", "known_hosts") }
	secrets := remote.MemorySecrets{domain.SecretPassword: testPassword}

	t.Run("trust saves the key and the next dial is verified", func(t *testing.T) {
		home := t.TempDir()
		prompter := trustingPrompter()
		fileSystem := dial(t, server.connection(), testEnvironment(t, home, prompter, secrets))
		if kinds := prompter.kinds(); len(kinds) != 1 || kinds[0] != domain.PromptHostKey {
			t.Fatalf("prompts %v, expected one hostKey prompt", kinds)
		}
		prompt := prompter.asked[0]
		if prompt.Details["fingerprintSha256"] != ssh.FingerprintSHA256(server.hostKey.PublicKey()) ||
			prompt.Details["port"] != strconv.Itoa(server.port) || prompt.SessionID != "session" {
			t.Fatalf("prompt details %+v", prompt)
		}
		if !strings.HasSuffix(fileSystem.Info().Security, hostKeyTrusted) {
			t.Fatalf("security %q", fileSystem.Info().Security)
		}
		content, err := os.ReadFile(knownHostsFile(home))
		if err != nil || !strings.Contains(string(content), "[127.0.0.1]:"+strconv.Itoa(server.port)) {
			t.Fatalf("known_hosts holds %q, %v", content, err)
		}

		second := trustingPrompter()
		again := dial(t, server.connection(), testEnvironment(t, home, second, secrets))
		if len(second.kinds()) != 0 || again.Info().Security != "ssh-ed25519 · "+hostKeyVerified {
			t.Fatalf("second dial asked %v, security %q", second.kinds(), again.Info().Security)
		}
	})

	t.Run("connect once saves nothing", func(t *testing.T) {
		home := t.TempDir()
		prompter := &scriptedPrompter{answer: func(domain.Prompt) domain.PromptAnswer {
			return domain.PromptAnswer{Choice: domain.ChoiceConnectOnce}
		}}
		dial(t, server.connection(), testEnvironment(t, home, prompter, secrets))
		if _, err := os.Stat(knownHostsFile(home)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("known_hosts exists after connect once: %v", err)
		}
	})

	t.Run("cancel is denied", func(t *testing.T) {
		prompter := &scriptedPrompter{answer: func(domain.Prompt) domain.PromptAnswer {
			return domain.PromptAnswer{Choice: domain.ChoiceCancel}
		}}
		_, err := Dial(context.Background(), server.connection(), testEnvironment(t, t.TempDir(), prompter, secrets))
		if !failures.Is(err, failures.KindDenied) {
			t.Fatalf("cancel gave %v", err)
		}
	})

	t.Run("non-interactive is denied without asking", func(t *testing.T) {
		prompter := trustingPrompter()
		environment := testEnvironment(t, t.TempDir(), prompter, secrets)
		environment.Interactive = false
		_, err := Dial(context.Background(), server.connection(), environment)
		if !failures.Is(err, failures.KindDenied) || len(prompter.kinds()) != 0 {
			t.Fatalf("non-interactive gave %v after %v", err, prompter.kinds())
		}
	})
}

func TestChangedHostKey(t *testing.T) {
	server := startServer(t, serverOptions{password: testPassword})
	secrets := remote.MemorySecrets{domain.SecretPassword: testPassword}
	writeOldKey := func(t *testing.T) string {
		home := t.TempDir()
		knownHosts := sshconfiguration.OpenKnownHosts(sshconfiguration.KnownHostsFile(home))
		if err := knownHosts.Add("127.0.0.1", server.port, newHostKey(t).PublicKey()); err != nil {
			t.Fatal(err)
		}
		return home
	}
	answering := func(choice string) *scriptedPrompter {
		return &scriptedPrompter{answer: func(domain.Prompt) domain.PromptAnswer { return domain.PromptAnswer{Choice: choice} }}
	}

	t.Run("cancel fails with hostKeyChanged", func(t *testing.T) {
		prompter := answering(domain.ChoiceCancel)
		_, err := Dial(context.Background(), server.connection(), testEnvironment(t, writeOldKey(t), prompter, secrets))
		if !failures.Is(err, failures.KindHostKeyChanged) {
			t.Fatalf("cancel gave %v", err)
		}
		if kinds := prompter.kinds(); len(kinds) != 1 || kinds[0] != domain.PromptChangedHostKey {
			t.Fatalf("prompts %v", kinds)
		}
		if prompter.asked[0].Details["knownHostsLine"] != "1" || prompter.asked[0].Details["oldFingerprintSha256"] == prompter.asked[0].Details["newFingerprintSha256"] {
			t.Fatalf("details %v", prompter.asked[0].Details)
		}
	})

	t.Run("replace rewrites known_hosts", func(t *testing.T) {
		home := writeOldKey(t)
		dial(t, server.connection(), testEnvironment(t, home, answering(domain.ChoiceReplace), secrets))
		result, err := sshconfiguration.OpenKnownHosts(sshconfiguration.KnownHostsFile(home)).Check("127.0.0.1", server.port, server.hostKey.PublicKey())
		if err != nil || result.Status != sshconfiguration.KnownHostMatches {
			t.Fatalf("after replace the key is %s, %v", result.Status, err)
		}
	})

	t.Run("non-interactive fails with hostKeyChanged", func(t *testing.T) {
		environment := testEnvironment(t, writeOldKey(t), answering(domain.ChoiceReplace), secrets)
		environment.Interactive = false
		if _, err := Dial(context.Background(), server.connection(), environment); !failures.Is(err, failures.KindHostKeyChanged) {
			t.Fatalf("non-interactive gave %v", err)
		}
	})
}

func TestPasswordSignIn(t *testing.T) {
	server := startServer(t, serverOptions{password: testPassword})
	home := t.TempDir()
	dial(t, server.connection(), testEnvironment(t, home, trustingPrompter(), remote.MemorySecrets{domain.SecretPassword: testPassword}))

	t.Run("wrong stored password non-interactive", func(t *testing.T) {
		environment := testEnvironment(t, home, trustingPrompter(), remote.MemorySecrets{domain.SecretPassword: "wrong"})
		environment.Interactive = false
		_, err := Dial(context.Background(), server.connection(), environment)
		if !failures.Is(err, failures.KindAuthenticationFailed) || !strings.Contains(failures.MessageOf(err), "refused the password") {
			t.Fatalf("wrong password gave %v", err)
		}
	})

	t.Run("prompted password is remembered once it works", func(t *testing.T) {
		attempts := 0
		prompter := &scriptedPrompter{answer: func(prompt domain.Prompt) domain.PromptAnswer {
			if prompt.Kind != domain.PromptSecret || prompt.Details["purpose"] != "password" {
				return domain.PromptAnswer{Choice: domain.ChoiceCancel}
			}
			attempts++
			if attempts == 1 {
				return domain.PromptAnswer{Choice: domain.ChoiceContinue, Value: "typo"}
			}
			return domain.PromptAnswer{Choice: domain.ChoiceContinue, Value: testPassword, Remember: true}
		}}
		secrets := remote.MemorySecrets{}
		dial(t, server.connection(), testEnvironment(t, home, prompter, secrets))
		if attempts != 2 || secrets[domain.SecretPassword] != testPassword {
			t.Fatalf("attempts %d, remembered %q", attempts, secrets[domain.SecretPassword])
		}
	})

	t.Run("canceled password prompt", func(t *testing.T) {
		prompter := &scriptedPrompter{answer: func(domain.Prompt) domain.PromptAnswer { return domain.PromptAnswer{Choice: domain.ChoiceCancel} }}
		_, err := Dial(context.Background(), server.connection(), testEnvironment(t, home, prompter, nil))
		if !failures.Is(err, failures.KindCanceled) {
			t.Fatalf("cancel gave %v", err)
		}
	})
}

func TestKeyboardInteractiveCode(t *testing.T) {
	server := startServer(t, serverOptions{codeQuestion: "Verification code: "})
	prompter := &scriptedPrompter{answer: func(prompt domain.Prompt) domain.PromptAnswer {
		switch prompt.Kind {
		case domain.PromptHostKey:
			return domain.PromptAnswer{Choice: domain.ChoiceTrust}
		case domain.PromptCode:
			return domain.PromptAnswer{Choice: domain.ChoiceContinue, Value: testPromptCode}
		}
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}
	}}
	dial(t, server.connection(), testEnvironment(t, t.TempDir(), prompter, nil))
	var code *domain.Prompt
	for index := range prompter.asked {
		if prompter.asked[index].Kind == domain.PromptCode {
			code = &prompter.asked[index]
		}
	}
	if code == nil || code.Details["question"] != "Verification code:" || code.Details["echo"] != "true" || code.Title != "Two-factor" {
		t.Fatalf("code prompt %+v among %v", code, prompter.kinds())
	}
}

// writeEncryptedKey writes a new ed25519 key protected by a passphrase.
func writeEncryptedKey(t *testing.T, directory string, passphrase string) (string, ssh.PublicKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(private, "test", []byte(passphrase))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "id_test")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return path, key
}

func TestKeyFilePassphrase(t *testing.T) {
	keyFile, key := writeEncryptedKey(t, t.TempDir(), "open sesame")
	server := startServer(t, serverOptions{authorizedKey: key})
	connection := server.connection()
	connection.Authentication = domain.AuthenticationKeyFile
	connection.SFTP.IdentityFile = keyFile

	attempts := 0
	prompter := &scriptedPrompter{answer: func(prompt domain.Prompt) domain.PromptAnswer {
		switch {
		case prompt.Kind == domain.PromptHostKey:
			return domain.PromptAnswer{Choice: domain.ChoiceTrust}
		case prompt.Kind == domain.PromptSecret && prompt.Details["purpose"] == "passphrase" && prompt.Details["keyFile"] == keyFile:
			attempts++
			if attempts == 1 {
				return domain.PromptAnswer{Choice: domain.ChoiceContinue, Value: "wrong"}
			}
			return domain.PromptAnswer{Choice: domain.ChoiceContinue, Value: "open sesame", Remember: true}
		}
		return domain.PromptAnswer{Choice: domain.ChoiceCancel}
	}}
	secrets := remote.MemorySecrets{}
	home := t.TempDir()
	dial(t, connection, testEnvironment(t, home, prompter, secrets))
	if attempts != 2 || secrets[domain.SecretPassphrase] != "open sesame" {
		t.Fatalf("attempts %d, remembered %q", attempts, secrets[domain.SecretPassphrase])
	}

	// The stored passphrase opens the key without a question.
	quiet := trustingPrompter()
	dial(t, connection, testEnvironment(t, home, quiet, secrets))
	if len(quiet.kinds()) != 0 {
		t.Fatalf("stored passphrase still asked %v", quiet.kinds())
	}
}

func TestAgentSignIn(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := ssh.NewSignerFromKey(private)
	server := startServer(t, serverOptions{authorizedKey: signer.PublicKey(), password: testPassword})

	// Unix socket paths are short on macOS: the temporary folder of the test
	// is too deep.
	directory, err := os.MkdirTemp("", "agent")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(directory) })
	socket := filepath.Join(directory, "a.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: private}); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { agent.ServeAgent(keyring, connection); connection.Close() }()
		}
	}()

	connection := server.connection()
	connection.Authentication = domain.AuthenticationAgent
	prompter := trustingPrompter()
	environment := testEnvironment(t, t.TempDir(), prompter, nil)
	t.Setenv("SSH_AUTH_SOCK", socket)
	dial(t, connection, environment)
	for _, kind := range prompter.kinds() {
		if kind != domain.PromptHostKey {
			t.Fatalf("the agent key should sign in before any password question, asked %v", prompter.kinds())
		}
	}
}

func TestUnreachablePort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	connection := domain.Connection{Protocol: domain.ProtocolSFTP, Host: "127.0.0.1", Port: port, User: testUser, Authentication: domain.AuthenticationPassword, SFTP: &domain.SFTPOptions{}}
	_, err = Dial(context.Background(), connection, testEnvironment(t, t.TempDir(), trustingPrompter(), nil))
	if !failures.Is(err, failures.KindUnreachable) || !strings.Contains(failures.MessageOf(err), "refused") {
		t.Fatalf("closed port gave %v", err)
	}
}

func TestProxyCommandNotSupported(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	configuration := "Host behind\n  HostName 127.0.0.1\n  ProxyCommand nc %h %p\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(configuration), 0o600); err != nil {
		t.Fatal(err)
	}
	connection := domain.Connection{Protocol: domain.ProtocolSFTP, Host: "behind", Authentication: domain.AuthenticationAgent, SFTP: &domain.SFTPOptions{UseSSHConfiguration: true}}
	_, err := Dial(context.Background(), connection, testEnvironment(t, home, trustingPrompter(), nil))
	if !failures.Is(err, failures.KindNotSupported) {
		t.Fatalf("ProxyCommand gave %v", err)
	}
}

func TestSSHConfigurationApplies(t *testing.T) {
	server := startServer(t, serverOptions{password: testPassword})
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	configuration := "Host alias\n  HostName 127.0.0.1\n  Port " + strconv.Itoa(server.port) + "\n  User " + testUser + "\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(configuration), 0o600); err != nil {
		t.Fatal(err)
	}
	connection := domain.Connection{Protocol: domain.ProtocolSFTP, Host: "alias", Authentication: domain.AuthenticationPassword, SFTP: &domain.SFTPOptions{UseSSHConfiguration: true}}
	fileSystem := dial(t, connection, testEnvironment(t, home, trustingPrompter(), remote.MemorySecrets{domain.SecretPassword: testPassword}))
	if fileSystem.Info().User != testUser {
		t.Fatalf("user %q", fileSystem.Info().User)
	}
}

func TestJumpHost(t *testing.T) {
	target := startServer(t, serverOptions{password: testPassword})
	jump := startServer(t, serverOptions{password: "jump secret", forward: true})
	jumpConnection := jump.connection()
	jumpConnection.ID = "jump"
	connection := target.connection()
	connection.SFTP.JumpConnectionID = jumpConnection.ID

	prompter := trustingPrompter()
	environment := testEnvironment(t, t.TempDir(), prompter, remote.MemorySecrets{domain.SecretPassword: testPassword})
	environment.ResolveConnection = func(identifier string) (domain.Connection, bool) {
		return jumpConnection, identifier == jumpConnection.ID
	}
	environment.SecretsFor = func(identifier string) remote.SecretSource {
		if identifier == jumpConnection.ID {
			return remote.MemorySecrets{domain.SecretPassword: "jump secret"}
		}
		return nil
	}
	fileSystem := dial(t, connection, environment)
	if err := os.WriteFile(filepath.Join(target.root, "through.txt"), []byte("jumped"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := fileSystem.OpenRead(context.Background(), filepath.Join(target.root, "through.txt"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if content, _ := io.ReadAll(reader); string(content) != "jumped" {
		t.Fatalf("read %q", content)
	}
	if kinds := prompter.kinds(); len(kinds) != 2 {
		t.Fatalf("expected a host key prompt for each server, got %v", kinds)
	}

	t.Run("a missing jump connection fails", func(t *testing.T) {
		environment.ResolveConnection = func(string) (domain.Connection, bool) { return domain.Connection{}, false }
		if _, err := Dial(context.Background(), connection, environment); !failures.Is(err, failures.KindNotFound) {
			t.Fatalf("missing jump gave %v", err)
		}
	})
}

func TestPermissionsAndFreeSpace(t *testing.T) {
	server := startServer(t, serverOptions{password: testPassword})
	fileSystem := dial(t, server.connection(), testEnvironment(t, t.TempDir(), trustingPrompter(), remote.MemorySecrets{domain.SecretPassword: testPassword}))
	ctx := context.Background()
	folder := filepath.Join(server.root, "tree")
	remotetest.MakeFolder(t, fileSystem, folder)
	remotetest.Write(t, fileSystem, filepath.Join(folder, "file.txt"), []byte("x"))

	setter, ok := fileSystem.(remote.PermissionSetter)
	if !ok {
		t.Fatal("the SFTP file system does not set permissions")
	}
	if err := setter.SetPermissions(ctx, folder, 0o750, true); err != nil {
		t.Fatal(err)
	}
	for path, expected := range map[string]string{folder: "drwxr-x---", filepath.Join(folder, "file.txt"): "-rwxr-x---"} {
		entry, err := fileSystem.Stat(ctx, path)
		if err != nil || entry.Permissions != expected {
			t.Fatalf("%s has %q, expected %q (%v)", path, entry.Permissions, expected, err)
		}
	}

	if !fileSystem.Capabilities().FreeSpace {
		t.Fatal("the test server offers statvfs")
	}
	free, err := fileSystem.(remote.SpaceReporter).FreeSpace(ctx, folder)
	if err != nil || free <= 0 {
		t.Fatalf("free space %d, %v", free, err)
	}
	listing, err := fileSystem.List(ctx, server.root, "")
	if err != nil || listing.FreeSpace <= 0 {
		t.Fatalf("listing free space %d, %v", listing.FreeSpace, err)
	}
	if err := fileSystem.(remote.Pinger).Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
}

func TestLinks(t *testing.T) {
	server := startServer(t, serverOptions{password: testPassword})
	fileSystem := dial(t, server.connection(), testEnvironment(t, t.TempDir(), trustingPrompter(), remote.MemorySecrets{domain.SecretPassword: testPassword}))
	if err := os.Mkdir(filepath.Join(server.root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(server.root, "real"), filepath.Join(server.root, "shortcut")); err != nil {
		t.Fatal(err)
	}
	entry, err := fileSystem.Stat(context.Background(), filepath.Join(server.root, "shortcut"))
	if err != nil || entry.Kind != domain.EntryLink || !entry.LinkToFolder || entry.LinkTarget == "" || !entry.IsFolder() {
		t.Fatalf("link entry %+v, %v", entry, err)
	}
}

func TestErrorTranslation(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		expected failures.Kind
	}{
		{"missing", os.ErrNotExist, failures.KindNotFound},
		{"permission", os.ErrPermission, failures.KindPermissionDenied},
		{"unsupported", &pkgsftp.StatusError{Code: statusOpUnsupported}, failures.KindNotSupported},
		{"generic failure", &pkgsftp.StatusError{Code: statusFailure}, failures.KindConflict},
		{"connection lost", pkgsftp.ErrSSHFxConnectionLost, failures.KindConnectionLost},
		{"unexpected end", io.ErrUnexpectedEOF, failures.KindConnectionLost},
		{"closed", net.ErrClosed, failures.KindConnectionLost},
		{"already typed", failures.New(failures.KindNoSpace, "full"), failures.KindNoSpace},
	}
	for _, current := range cases {
		t.Run(current.name, func(t *testing.T) {
			if kind := failures.KindOf(translate(current.err, "/path")); kind != current.expected {
				t.Fatalf("%v became %q, expected %q", current.err, kind, current.expected)
			}
		})
	}
	if translate(nil, "/path") != nil {
		t.Fatal("nil must stay nil")
	}
}

func TestPermissionsText(t *testing.T) {
	cases := []struct {
		mode     os.FileMode
		expected string
	}{
		{0o644, "-rw-r--r--"},
		{os.ModeDir | 0o755, "drwxr-xr-x"},
		{os.ModeSymlink | 0o777, "lrwxrwxrwx"},
		{0o600, "-rw-------"},
	}
	for _, current := range cases {
		if got := permissionsText(current.mode); got != current.expected {
			t.Errorf("%v gave %q, expected %q", current.mode, got, current.expected)
		}
	}
}
