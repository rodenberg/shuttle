package ftp

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/remotetest"
	"shuttle/src/shared/failures"
)

const conformanceLargeFileSize = 2 * 1024 * 1024

func TestConformancePlain(t *testing.T) {
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		port := startServer(t, serverOptions{})
		fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(savedPassword(), nil, nil))
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		return fileSystem, "/"
	}, remotetest.Options{LargeFileSize: conformanceLargeFileSize})
}

func TestConformanceWithoutMachineListings(t *testing.T) {
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		port := startServer(t, serverOptions{noMachine: true})
		fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(savedPassword(), nil, nil))
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		if !fileSystem.Capabilities().MinutePrecision {
			t.Fatal("a server without MLSD must report minute precision")
		}
		return fileSystem, "/"
	}, remotetest.Options{LargeFileSize: conformanceLargeFileSize, NoModifiedTime: true})
}

func TestConformanceExplicitTLS(t *testing.T) {
	certificates, certificate := selfSignedCertificate(t)
	trust := newFakeTrust(Fingerprint(certificate))
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		port := startServer(t, serverOptions{tls: "explicit", certificates: certificates})
		fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(savedPassword(), nil, trust))
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		if info := fileSystem.Info(); info.Insecure || !strings.HasPrefix(info.Security, "TLS") {
			t.Fatalf("explicit TLS reported %+v", info)
		}
		return fileSystem, "/"
	}, remotetest.Options{LargeFileSize: conformanceLargeFileSize})
}

func TestConformanceImplicitTLS(t *testing.T) {
	certificates, certificate := selfSignedCertificate(t)
	trust := newFakeTrust(Fingerprint(certificate))
	remotetest.Run(t, func(t *testing.T) (remote.FileSystem, string) {
		port := startServer(t, serverOptions{tls: "implicit", certificates: certificates})
		fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionImplicit), testEnvironment(savedPassword(), nil, trust))
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		if !strings.Contains(fileSystem.Info().SecurityDetail, "Implicit TLS") {
			t.Fatalf("implicit TLS detail is %q", fileSystem.Info().SecurityDetail)
		}
		return fileSystem, "/"
	}, remotetest.Options{LargeFileSize: conformanceLargeFileSize})
}

func TestCertificatePrompt(t *testing.T) {
	certificates, certificate := selfSignedCertificate(t)
	cases := []struct {
		name        string
		choice      string
		wantFailure failures.Kind
		wantTrusted bool
	}{
		{"cancel", domain.ChoiceCancel, failures.KindCertificateUntrusted, false},
		{"connect once", domain.ChoiceConnectOnce, "", false},
		{"trust", domain.ChoiceTrust, "", true},
	}
	for _, current := range cases {
		t.Run(current.name, func(t *testing.T) {
			port := startServer(t, serverOptions{tls: "explicit", certificates: certificates})
			trust := newFakeTrust()
			prompter := &fakePrompter{answers: map[string]domain.PromptAnswer{domain.PromptCertificate: {Choice: current.choice}}}
			_, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(savedPassword(), prompter, trust))
			if current.wantFailure != "" {
				if !failures.Is(err, current.wantFailure) {
					t.Fatalf("dial gave %v, expected %s", err, current.wantFailure)
				}
			} else if err != nil {
				t.Fatalf("dial: %v", err)
			}
			if kinds := prompter.kinds(); !slices.Equal(kinds, []string{domain.PromptCertificate}) {
				t.Fatalf("prompts asked: %v", kinds)
			}
			details := prompter.asked[0].Details
			if details["fingerprintSha256"] != Fingerprint(certificate) || details["subject"] == "" || details["problem"] == "" {
				t.Fatalf("certificate prompt details: %v", details)
			}
			if trusted := len(trust.saved) == 1; trusted != current.wantTrusted {
				t.Fatalf("certificates saved: %+v", trust.saved)
			}
			if current.wantTrusted && (trust.saved[0].Host != "127.0.0.1" || trust.saved[0].Port != port) {
				t.Fatalf("saved certificate: %+v", trust.saved[0])
			}
		})
	}
}

func TestTrustedCertificateIsNotAskedAgain(t *testing.T) {
	certificates, _ := selfSignedCertificate(t)
	port := startServer(t, serverOptions{tls: "explicit", certificates: certificates})
	trust := newFakeTrust()
	prompter := &fakePrompter{answers: map[string]domain.PromptAnswer{domain.PromptCertificate: {Choice: domain.ChoiceTrust}}}
	if _, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(savedPassword(), prompter, trust)); err != nil {
		t.Fatalf("first dial: %v", err)
	}
	second := &fakePrompter{}
	if _, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(savedPassword(), second, trust)); err != nil {
		t.Fatalf("second dial: %v", err)
	}
	if len(second.asked) != 0 {
		t.Fatalf("a trusted certificate was asked about again: %v", second.kinds())
	}
}

func TestNonInteractiveDialRefusesUntrustedCertificate(t *testing.T) {
	certificates, _ := selfSignedCertificate(t)
	port := startServer(t, serverOptions{tls: "explicit", certificates: certificates})
	_, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(savedPassword(), nil, newFakeTrust()))
	if !failures.Is(err, failures.KindCertificateUntrusted) {
		t.Fatalf("dial gave %v", err)
	}
}

func TestCertificateIsSettledBeforePasswordIsAsked(t *testing.T) {
	certificates, _ := selfSignedCertificate(t)
	port := startServer(t, serverOptions{tls: "explicit", certificates: certificates})
	prompter := &fakePrompter{answers: map[string]domain.PromptAnswer{
		domain.PromptCertificate: {Choice: domain.ChoiceConnectOnce},
		domain.PromptSecret:      {Choice: domain.ChoiceContinue, Value: testPassword},
	}}
	if _, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(remote.MemorySecrets{}, prompter, newFakeTrust())); err != nil {
		t.Fatalf("dial: %v", err)
	}
	if kinds := prompter.kinds(); !slices.Equal(kinds, []string{domain.PromptCertificate, domain.PromptSecret}) {
		t.Fatalf("prompts asked in order %v", kinds)
	}
}

func TestPlainFallbackPrompt(t *testing.T) {
	cases := []struct {
		name        string
		choice      string
		wantFailure failures.Kind
	}{
		{"cancel", domain.ChoiceCancel, failures.KindNotEncrypted},
		{"connect plain", domain.ChoiceConnectPlain, ""},
	}
	for _, current := range cases {
		t.Run(current.name, func(t *testing.T) {
			port := startServer(t, serverOptions{})
			prompter := &fakePrompter{answers: map[string]domain.PromptAnswer{domain.PromptPlainConnection: {Choice: current.choice}}}
			fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(savedPassword(), prompter, nil))
			if current.wantFailure != "" {
				if !failures.Is(err, current.wantFailure) {
					t.Fatalf("dial gave %v, expected %s", err, current.wantFailure)
				}
				return
			}
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			if info := fileSystem.Info(); !info.Insecure || info.Security != "Not encrypted" {
				t.Fatalf("plain connection reported %+v", info)
			}
			if kinds := prompter.kinds(); !slices.Equal(kinds, []string{domain.PromptPlainConnection}) {
				t.Fatalf("prompts asked: %v", kinds)
			}
		})
	}
}

func TestNonInteractivePlainFallbackFails(t *testing.T) {
	port := startServer(t, serverOptions{})
	_, err := dialTest(t, testConnection(port, domain.FTPEncryptionExplicit), testEnvironment(savedPassword(), nil, nil))
	if !failures.Is(err, failures.KindNotEncrypted) {
		t.Fatalf("dial gave %v", err)
	}
}

func TestPasswordPrompt(t *testing.T) {
	port := startServer(t, serverOptions{})
	secrets := remote.MemorySecrets{}
	prompter := &fakePrompter{answers: map[string]domain.PromptAnswer{domain.PromptSecret: {Choice: domain.ChoiceContinue, Value: testPassword, Remember: true}}}
	if _, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(secrets, prompter, nil)); err != nil {
		t.Fatalf("dial: %v", err)
	}
	if secrets[domain.SecretPassword] != testPassword {
		t.Fatalf("the typed password was not remembered: %v", secrets)
	}
	if details := prompter.asked[0].Details; details["purpose"] != domain.SecretPassword || details["user"] != testUser {
		t.Fatalf("password prompt details: %v", details)
	}
}

func TestPasswordIsAskedAgainOnceAfterRefusal(t *testing.T) {
	port := startServer(t, serverOptions{})
	prompter := &fakePrompter{answers: map[string]domain.PromptAnswer{domain.PromptSecret: {Choice: domain.ChoiceContinue, Value: testPassword}}}
	if _, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(remote.MemorySecrets{domain.SecretPassword: "wrong"}, prompter, nil)); err != nil {
		t.Fatalf("dial: %v", err)
	}
	if len(prompter.asked) != 1 {
		t.Fatalf("prompts asked: %v", prompter.kinds())
	}

	refusing := &fakePrompter{answers: map[string]domain.PromptAnswer{domain.PromptSecret: {Choice: domain.ChoiceContinue, Value: "still wrong"}}}
	_, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(remote.MemorySecrets{domain.SecretPassword: "wrong"}, refusing, nil))
	if !failures.Is(err, failures.KindAuthenticationFailed) || len(refusing.asked) != 1 {
		t.Fatalf("dial gave %v after %d prompts", err, len(refusing.asked))
	}
}

func TestWrongPasswordIsAuthenticationFailed(t *testing.T) {
	port := startServer(t, serverOptions{})
	_, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(remote.MemorySecrets{domain.SecretPassword: "wrong"}, nil, nil))
	if !failures.Is(err, failures.KindAuthenticationFailed) {
		t.Fatalf("dial gave %v", err)
	}
}

func TestMissingPasswordWithoutPromptsFails(t *testing.T) {
	port := startServer(t, serverOptions{})
	_, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(remote.MemorySecrets{}, nil, nil))
	if !failures.Is(err, failures.KindAuthenticationFailed) {
		t.Fatalf("dial gave %v", err)
	}
}

func TestUnreachableServer(t *testing.T) {
	port := startServer(t, serverOptions{})
	_ = port
	connection := testConnection(1, domain.FTPEncryptionNone)
	_, err := dialTest(t, connection, testEnvironment(savedPassword(), nil, nil))
	if !failures.Is(err, failures.KindUnreachable) {
		t.Fatalf("dial gave %v", err)
	}
}

func TestPasswordIsMaskedInTheLog(t *testing.T) {
	port := startServer(t, serverOptions{})
	logger := &recordingLogger{}
	environment := testEnvironment(savedPassword(), nil, nil)
	environment.Log = logger
	if _, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), environment); err != nil {
		t.Fatalf("dial: %v", err)
	}
	lines := logger.all()
	if !slices.Contains(lines, remote.LogOut+" "+maskedPassword) || !slices.Contains(lines, remote.LogOut+" USER "+testUser) {
		t.Fatalf("log lines: %v", lines)
	}
	for _, line := range lines {
		if strings.Contains(line, testPassword) {
			t.Fatalf("the password is in the log: %q", line)
		}
	}
}

func TestBannerAndHome(t *testing.T) {
	port := startServer(t, serverOptions{})
	fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(savedPassword(), nil, nil))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if info := fileSystem.Info(); info.Banner != "Welcome to the test server" || info.HomePath != "/" || info.User != testUser {
		t.Fatalf("info: %+v", info)
	}
}

func TestPermissionsHashAndPing(t *testing.T) {
	port := startServer(t, serverOptions{noMachine: true})
	fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(savedPassword(), nil, nil))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	ctx := context.Background()
	remotetest.MakeFolder(t, fileSystem, "/tree")
	remotetest.Write(t, fileSystem, "/tree/file.txt", []byte("abc"))
	if err := fileSystem.(remote.PermissionSetter).SetPermissions(ctx, "/tree", 0o700, true); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	listing, err := fileSystem.List(ctx, "/tree", "")
	if err != nil || len(listing.Entries) != 1 {
		t.Fatalf("list: %+v %v", listing, err)
	}
	if permissions := listing.Entries[0].Permissions; permissions != "-rwx------" {
		t.Fatalf("permissions after chmod: %q", permissions)
	}
	digest, err := fileSystem.(remote.Hasher).Hash(ctx, "/tree/file.txt", "sha256")
	if err != nil || digest != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("hash: %q %v", digest, err)
	}
	if err := fileSystem.(remote.Pinger).Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
}

func TestOperationLockWaitsForOpenReader(t *testing.T) {
	port := startServer(t, serverOptions{})
	fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(savedPassword(), nil, nil))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	remotetest.Write(t, fileSystem, "/file.txt", []byte("content"))
	reader, err := fileSystem.OpenRead(context.Background(), "/file.txt", 0)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	waiting, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := fileSystem.Stat(waiting, "/file.txt"); !failures.Is(err, failures.KindCanceled) {
		t.Fatalf("a stat during a read gave %v, expected to wait then cancel", err)
	}
	if _, err := io.ReadAll(reader); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := fileSystem.Stat(context.Background(), "/file.txt"); err != nil {
		t.Fatalf("stat after the read: %v", err)
	}
}

func TestCanceledUploadEnds(t *testing.T) {
	port := startServer(t, serverOptions{})
	fileSystem, err := dialTest(t, testConnection(port, domain.FTPEncryptionNone), testEnvironment(savedPassword(), nil, nil))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	writer, err := fileSystem.OpenWrite(ctx, "/canceled.bin", 0, remote.WriteOptions{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := writer.Write([]byte("some")); err != nil {
		t.Fatalf("write: %v", err)
	}
	cancel()
	if _, err := writer.Write([]byte("more")); err == nil {
		t.Fatal("a write after the cancel succeeded")
	}
	if err := writer.Abort(context.Background(), false); err != nil {
		t.Fatalf("abort: %v", err)
	}
	if _, err := fileSystem.Stat(context.Background(), "/canceled.bin"); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("stat after the canceled upload: %v", err)
	}
}
