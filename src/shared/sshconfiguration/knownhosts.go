package sshconfiguration

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const (
	knownHostsDirectoryMode = 0o700
	knownHostsFileMode      = 0o600
	// hashedHostPrefix starts a host name hashed by HashKnownHosts.
	hashedHostPrefix = "|1|"
	hashedHostParts  = 4
)

// KnownHostStatus tells what known_hosts says about a key.
type KnownHostStatus string

// Statuses of a host key.
const (
	KnownHostMatches KnownHostStatus = "matches"
	KnownHostUnknown KnownHostStatus = "unknown"
	KnownHostChanged KnownHostStatus = "changed"
)

// KnownHostResult is the outcome of a check, with the saved key when it
// changed.
type KnownHostResult struct {
	Status      KnownHostStatus
	SavedKey    ssh.PublicKey
	SavedLine   int
	SavedInFile string
}

// KnownHosts reads and appends to a known_hosts file, hashed entries
// included. It is safe for concurrent use within this process.
type KnownHosts struct {
	path  string
	mutex sync.Mutex
}

// OpenKnownHosts uses the file at path (normally ~/.ssh/known_hosts),
// which may not exist yet.
func OpenKnownHosts(path string) *KnownHosts {
	return &KnownHosts{path: path}
}

// Path returns the file.
func (knownHosts *KnownHosts) Path() string { return knownHosts.path }

// knownHostEntry is one usable line of the file.
type knownHostEntry struct {
	line     int
	patterns []string
	key      ssh.PublicKey
}

// Check compares the key a server offered with the saved ones.
func (knownHosts *KnownHosts) Check(host string, port int, key ssh.PublicKey) (KnownHostResult, error) {
	knownHosts.mutex.Lock()
	defer knownHosts.mutex.Unlock()
	entries, err := knownHosts.read()
	if err != nil {
		return KnownHostResult{Status: KnownHostUnknown}, err
	}
	address := normalizedAddress(host, port)
	marshaled := key.Marshal()
	var changed *knownHostEntry
	for index := range entries {
		entry := &entries[index]
		if !matchesPatterns(entry.patterns, address) {
			continue
		}
		if bytes.Equal(entry.key.Marshal(), marshaled) {
			return KnownHostResult{Status: KnownHostMatches, SavedKey: entry.key, SavedLine: entry.line, SavedInFile: knownHosts.path}, nil
		}
		if changed == nil && entry.key.Type() == key.Type() {
			changed = entry
		}
	}
	if changed != nil {
		return KnownHostResult{Status: KnownHostChanged, SavedKey: changed.key, SavedLine: changed.line, SavedInFile: knownHosts.path}, nil
	}
	return KnownHostResult{Status: KnownHostUnknown}, nil
}

// read parses the file; a missing file has no entries.
func (knownHosts *KnownHosts) read() ([]knownHostEntry, error) {
	content, err := os.ReadFile(knownHosts.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", knownHosts.path, err)
	}
	entries := []knownHostEntry{}
	for index, line := range strings.Split(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		marker, hosts, key, _, _, err := ssh.ParseKnownHosts([]byte(trimmed))
		if err != nil || marker != "" {
			// Revoked keys and certificate authorities are not host keys.
			continue
		}
		entries = append(entries, knownHostEntry{line: index + 1, patterns: hosts, key: key})
	}
	return entries, nil
}

// Add appends the key of a host, creating the file and its folder.
func (knownHosts *KnownHosts) Add(host string, port int, key ssh.PublicKey) error {
	knownHosts.mutex.Lock()
	defer knownHosts.mutex.Unlock()
	return knownHosts.append(host, port, key)
}

func (knownHosts *KnownHosts) append(host string, port int, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(knownHosts.path), knownHostsDirectoryMode); err != nil {
		return fmt.Errorf("creating the folder of %s: %w", knownHosts.path, err)
	}
	prefix := ""
	if content, err := os.ReadFile(knownHosts.path); err == nil && len(content) > 0 && content[len(content)-1] != '\n' {
		prefix = "\n"
	}
	file, err := os.OpenFile(knownHosts.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, knownHostsFileMode)
	if err != nil {
		return fmt.Errorf("opening %s: %w", knownHosts.path, err)
	}
	line := knownhosts.Line([]string{normalizedAddress(host, port)}, key)
	if _, err := file.WriteString(prefix + line + "\n"); err != nil {
		file.Close()
		return fmt.Errorf("writing %s: %w", knownHosts.path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", knownHosts.path, err)
	}
	return nil
}

// Replace removes the saved keys of a host and adds the new one.
func (knownHosts *KnownHosts) Replace(host string, port int, key ssh.PublicKey) error {
	knownHosts.mutex.Lock()
	defer knownHosts.mutex.Unlock()
	content, err := os.ReadFile(knownHosts.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("reading %s: %w", knownHosts.path, err)
	}
	address := normalizedAddress(host, port)
	kept := []string{}
	for _, line := range strings.Split(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			marker, hosts, _, _, _, err := ssh.ParseKnownHosts([]byte(trimmed))
			if err == nil && marker == "" && matchesPatterns(hosts, address) {
				continue
			}
		}
		kept = append(kept, line)
	}
	rewritten := strings.TrimRight(strings.Join(kept, "\n"), "\n")
	if rewritten != "" {
		rewritten += "\n"
	}
	if err := writeFileAtomically(knownHosts.path, []byte(rewritten)); err != nil {
		return err
	}
	return knownHosts.append(host, port, key)
}

func writeFileAtomically(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), knownHostsDirectoryMode); err != nil {
		return fmt.Errorf("creating the folder of %s: %w", path, err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".known_hosts-*")
	if err != nil {
		return fmt.Errorf("rewriting %s: %w", path, err)
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(content); err != nil {
		temporary.Close()
		return fmt.Errorf("rewriting %s: %w", path, err)
	}
	if err := temporary.Chmod(knownHostsFileMode); err != nil {
		temporary.Close()
		return fmt.Errorf("rewriting %s: %w", path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("rewriting %s: %w", path, err)
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		return fmt.Errorf("rewriting %s: %w", path, err)
	}
	return nil
}

// normalizedAddress writes host and port as known_hosts does: the bare host
// for port 22, [host]:port otherwise.
func normalizedAddress(host string, port int) string {
	if port <= 0 {
		port = defaultPort
	}
	return knownhosts.Normalize(net.JoinHostPort(host, strconv.Itoa(port)))
}

// matchesPatterns applies the host patterns of one line: hashed names,
// wildcards and negations.
func matchesPatterns(patterns []string, address string) bool {
	matched := false
	for _, pattern := range patterns {
		negated := strings.HasPrefix(pattern, "!")
		pattern = strings.TrimPrefix(pattern, "!")
		if !matchesPattern(pattern, address) {
			continue
		}
		if negated {
			return false
		}
		matched = true
	}
	return matched
}

func matchesPattern(pattern string, address string) bool {
	if strings.HasPrefix(pattern, hashedHostPrefix) {
		return matchesHashed(pattern, address)
	}
	if strings.ContainsAny(pattern, "*?") {
		return wildcardMatch(strings.ToLower(pattern), strings.ToLower(address))
	}
	return strings.EqualFold(pattern, address)
}

// matchesHashed checks |1|salt|hash, the HMAC-SHA1 of the address keyed by
// the salt.
func matchesHashed(pattern string, address string) bool {
	parts := strings.Split(pattern, "|")
	if len(parts) != hashedHostParts {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte(address))
	return hmac.Equal(mac.Sum(nil), expected)
}

// wildcardMatch matches * (any run) and ? (one character), nothing else, so
// the brackets of [host]:port stay literal.
func wildcardMatch(pattern string, text string) bool {
	if pattern == "" {
		return text == ""
	}
	switch pattern[0] {
	case '*':
		for index := 0; index <= len(text); index++ {
			if wildcardMatch(pattern[1:], text[index:]) {
				return true
			}
		}
		return false
	case '?':
		return text != "" && wildcardMatch(pattern[1:], text[1:])
	default:
		return text != "" && text[0] == pattern[0] && wildcardMatch(pattern[1:], text[1:])
	}
}

// FingerprintSHA256 returns the "SHA256:..." fingerprint OpenSSH shows.
func FingerprintSHA256(key ssh.PublicKey) string {
	return ssh.FingerprintSHA256(key)
}

// FingerprintMD5 returns the legacy colon separated MD5 fingerprint.
func FingerprintMD5(key ssh.PublicKey) string {
	return ssh.FingerprintLegacyMD5(key)
}
