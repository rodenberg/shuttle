package sshconfiguration

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func newEd25519Key(t *testing.T) ssh.PublicKey {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func newECDSAKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func authorized(key ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

func TestCheck(t *testing.T) {
	saved := newEd25519Key(t)
	other := newEd25519Key(t)
	ecdsaOnly := newECDSAKey(t)
	revoked := newEd25519Key(t)
	lines := []string{
		"# a comment",
		"plain.example.com " + authorized(saved),
		"[ported.example.com]:2222 " + authorized(saved),
		knownhosts.Line([]string{knownhosts.HashHostname("hashed.example.com")}, saved),
		knownhosts.Line([]string{knownhosts.HashHostname("[hashed.example.com]:2200")}, saved),
		"*.wild.example.com,!bad.wild.example.com " + authorized(saved),
		"ecdsa.example.com " + authorized(ecdsaOnly),
		"@revoked * " + authorized(revoked),
		"@cert-authority *.example.com " + authorized(other),
		"not a valid line",
	}
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	knownHosts := OpenKnownHosts(path)

	cases := []struct {
		name     string
		host     string
		port     int
		key      ssh.PublicKey
		expected KnownHostStatus
		line     int
	}{
		{"plain host matches", "plain.example.com", 22, saved, KnownHostMatches, 2},
		{"plain host on another port is unknown", "plain.example.com", 2222, saved, KnownHostUnknown, 0},
		{"port entry matches", "ported.example.com", 2222, saved, KnownHostMatches, 3},
		{"port entry does not cover port 22", "ported.example.com", 22, saved, KnownHostUnknown, 0},
		{"hashed entry matches", "hashed.example.com", 22, saved, KnownHostMatches, 4},
		{"hashed port entry matches", "hashed.example.com", 2200, saved, KnownHostMatches, 5},
		{"hashed entry with another key changed", "hashed.example.com", 22, other, KnownHostChanged, 4},
		{"wildcard matches", "a.wild.example.com", 22, saved, KnownHostMatches, 6},
		{"negated wildcard is unknown", "bad.wild.example.com", 22, saved, KnownHostUnknown, 0},
		{"different key of the same type changed", "plain.example.com", 22, other, KnownHostChanged, 2},
		{"only another key type is unknown", "ecdsa.example.com", 22, saved, KnownHostUnknown, 0},
		{"revoked and authority lines are skipped", "any.example.com", 22, revoked, KnownHostUnknown, 0},
		{"host names ignore case", "PLAIN.example.com", 22, saved, KnownHostMatches, 2},
	}
	for _, current := range cases {
		t.Run(current.name, func(t *testing.T) {
			result, err := knownHosts.Check(current.host, current.port, current.key)
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != current.expected || result.SavedLine != current.line {
				t.Fatalf("status %s line %d, expected %s line %d", result.Status, result.SavedLine, current.expected, current.line)
			}
			if result.Status == KnownHostChanged && (result.SavedKey == nil || result.SavedInFile != path) {
				t.Fatalf("a changed key must report the saved one: %+v", result)
			}
		})
	}
}

func TestCheckMissingFileIsUnknown(t *testing.T) {
	result, err := OpenKnownHosts(filepath.Join(t.TempDir(), "missing")).Check("host", 22, newEd25519Key(t))
	if err != nil || result.Status != KnownHostUnknown {
		t.Fatalf("missing file gave %s, %v", result.Status, err)
	}
}

func TestAddCreatesFileAndFolder(t *testing.T) {
	home := t.TempDir()
	path := KnownHostsFile(home)
	knownHosts := OpenKnownHosts(path)
	first, second := newEd25519Key(t), newEd25519Key(t)
	if err := knownHosts.Add("one.example.com", 22, first); err != nil {
		t.Fatal(err)
	}
	folder, err := os.Stat(filepath.Dir(path))
	if err != nil || folder.Mode().Perm() != knownHostsDirectoryMode {
		t.Fatalf("folder %v, %v", folder.Mode(), err)
	}
	file, err := os.Stat(path)
	if err != nil || file.Mode().Perm() != knownHostsFileMode {
		t.Fatalf("file %v, %v", file.Mode(), err)
	}

	// A file without a final newline gets one before the next entry.
	content, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.TrimRight(string(content), "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := knownHosts.Add("two.example.com", 2222, second); err != nil {
		t.Fatal(err)
	}
	content, _ = os.ReadFile(path)
	lines := strings.Split(strings.TrimRight(string(content), "\n"), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[1], "[two.example.com]:2222 ") {
		t.Fatalf("known_hosts is %q", content)
	}
	for host, key := range map[string]ssh.PublicKey{"one.example.com": first} {
		if result, _ := knownHosts.Check(host, 22, key); result.Status != KnownHostMatches {
			t.Fatalf("%s is %s", host, result.Status)
		}
	}
	if result, _ := knownHosts.Check("two.example.com", 2222, second); result.Status != KnownHostMatches {
		t.Fatalf("two is %s", result.Status)
	}
}

func TestReplaceRemovesOldLines(t *testing.T) {
	old, replacement, unrelated := newEd25519Key(t), newEd25519Key(t), newEd25519Key(t)
	lines := []string{
		"# keep this comment",
		"target.example.com " + authorized(old),
		knownhosts.Line([]string{knownhosts.HashHostname("target.example.com")}, newECDSAKey(t)),
		"other.example.com " + authorized(unrelated),
	}
	path := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	knownHosts := OpenKnownHosts(path)
	if err := knownHosts.Replace("target.example.com", 22, replacement); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(path)
	text := string(content)
	if !strings.HasPrefix(text, "# keep this comment\n") || strings.Contains(text, authorized(old)) || strings.Count(text, "\n") != 3 {
		t.Fatalf("after replace:\n%s", text)
	}
	if result, _ := knownHosts.Check("target.example.com", 22, replacement); result.Status != KnownHostMatches {
		t.Fatalf("new key is %s", result.Status)
	}
	if result, _ := knownHosts.Check("other.example.com", 22, unrelated); result.Status != KnownHostMatches {
		t.Fatalf("other host is %s", result.Status)
	}
	if information, _ := os.Stat(path); information.Mode().Perm() != knownHostsFileMode {
		t.Fatalf("mode %v", information.Mode())
	}
}

func TestFingerprints(t *testing.T) {
	key := newEd25519Key(t)
	if !strings.HasPrefix(FingerprintSHA256(key), "SHA256:") || strings.Count(FingerprintMD5(key), ":") != 15 {
		t.Fatalf("fingerprints %s %s", FingerprintSHA256(key), FingerprintMD5(key))
	}
}
