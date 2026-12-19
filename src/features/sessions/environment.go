package sessions

import (
	"context"
	"strings"
	"sync"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
)

// sessionSecrets reads the secrets of a connection: those typed in the
// session first, then the stored ones.
type sessionSecrets struct {
	connectionID string
	saved        bool
	store        ConnectionSource

	mutex sync.Mutex
	typed map[string]string
}

func newSessionSecrets(connectionID string, saved bool, store ConnectionSource, typed map[string]string) *sessionSecrets {
	secrets := &sessionSecrets{connectionID: connectionID, saved: saved, store: store, typed: map[string]string{}}
	for name, value := range typed {
		if value != "" {
			secrets.typed[name] = value
		}
	}
	return secrets
}

// Secret returns a typed or stored secret.
func (secrets *sessionSecrets) Secret(name string) (string, bool) {
	secrets.mutex.Lock()
	value, found := secrets.typed[name]
	secrets.mutex.Unlock()
	if found {
		return value, true
	}
	if !secrets.saved || secrets.store == nil {
		return "", false
	}
	return secrets.store.SecretOf(secrets.connectionID, name)
}

// Remember keeps a secret typed in a prompt, in the Keychain when asked.
func (secrets *sessionSecrets) Remember(name string, value string, persist bool) {
	secrets.mutex.Lock()
	secrets.typed[name] = value
	secrets.mutex.Unlock()
	if persist && secrets.saved && secrets.store != nil {
		_ = secrets.store.RememberSecret(secrets.connectionID, name, value)
	}
}

// acceptedKeys remembers the host keys and certificates the user accepted
// in this run, so reconnections and transfer connections do not ask again.
type acceptedKeys struct {
	mutex        sync.Mutex
	fingerprints map[string]bool
}

func newAcceptedKeys() *acceptedKeys {
	return &acceptedKeys{fingerprints: map[string]bool{}}
}

func (keys *acceptedKeys) add(fingerprint string) {
	if fingerprint == "" {
		return
	}
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	keys.fingerprints[fingerprint] = true
}

func (keys *acceptedKeys) has(fingerprint string) bool {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	return keys.fingerprints[fingerprint]
}

// sessionPrompter passes questions to the user, remembering accepted keys.
// For background connections (reconnects, transfers) it answers the host
// key and certificate questions the user already answered, and refuses the
// rest except codes, which only the user can give.
type sessionPrompter struct {
	prompter   remote.Prompter
	accepted   *acceptedKeys
	sessionID  string
	background bool
}

// Ask answers or forwards a prompt.
func (prompter *sessionPrompter) Ask(ctx context.Context, prompt domain.Prompt) (domain.PromptAnswer, error) {
	prompt.SessionID = prompter.sessionID
	fingerprint := prompt.Details["fingerprintSha256"]
	if fingerprint == "" {
		fingerprint = prompt.Details["newFingerprintSha256"]
	}
	switch prompt.Kind {
	case domain.PromptHostKey, domain.PromptCertificate:
		if prompter.accepted.has(fingerprint) {
			return domain.PromptAnswer{Choice: domain.ChoiceConnectOnce}, nil
		}
		if prompter.background {
			return domain.PromptAnswer{Choice: domain.ChoiceCancel}, nil
		}
	case domain.PromptPlainConnection:
		if prompter.accepted.has("plain") {
			return domain.PromptAnswer{Choice: domain.ChoiceConnectPlain}, nil
		}
		if prompter.background {
			return domain.PromptAnswer{Choice: domain.ChoiceCancel}, nil
		}
	case domain.PromptChangedHostKey, domain.PromptSecret:
		if prompter.background {
			return domain.PromptAnswer{Choice: domain.ChoiceCancel}, nil
		}
	}
	answer, err := prompter.prompter.Ask(ctx, prompt)
	if err != nil {
		return answer, err
	}
	switch answer.Choice {
	case domain.ChoiceConnectOnce, domain.ChoiceTrust, domain.ChoiceReplace:
		prompter.accepted.add(fingerprint)
	case domain.ChoiceConnectPlain:
		prompter.accepted.add("plain")
	}
	return answer, nil
}

// logCapacity is how many protocol lines a session keeps in memory.
const logCapacity = 2000

// logFlushInterval groups new lines into one event.
const logFlushInterval = 250 * time.Millisecond

// sessionLog keeps the last protocol lines of a session and forwards them.
type sessionLog struct {
	sessionID string
	publish   func(domain.SessionLogEvent)
	file      *logFile
	now       func() time.Time

	mutex   sync.Mutex
	lines   []domain.LogLine
	unsent  []domain.LogLine
	flusher *time.Timer
}

func newSessionLog(sessionID string, publish func(domain.SessionLogEvent), file *logFile) *sessionLog {
	return &sessionLog{sessionID: sessionID, publish: publish, file: file, now: time.Now}
}

// Log records a line, masking anything that looks like a password.
func (log *sessionLog) Log(direction string, text string) {
	line := domain.LogLine{Time: log.now(), Direction: direction, Text: MaskSecrets(text)}
	log.mutex.Lock()
	log.lines = append(log.lines, line)
	if len(log.lines) > logCapacity {
		log.lines = append([]domain.LogLine{}, log.lines[len(log.lines)-logCapacity:]...)
	}
	log.unsent = append(log.unsent, line)
	if log.flusher == nil && log.publish != nil {
		log.flusher = time.AfterFunc(logFlushInterval, log.flush)
	}
	log.mutex.Unlock()
	if log.file != nil {
		log.file.write(log.sessionID, line)
	}
}

func (log *sessionLog) flush() {
	log.mutex.Lock()
	lines := log.unsent
	log.unsent = nil
	log.flusher = nil
	log.mutex.Unlock()
	if len(lines) > 0 {
		log.publish(domain.SessionLogEvent{SessionID: log.sessionID, Lines: lines})
	}
}

func (log *sessionLog) snapshot() []domain.LogLine {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	return append([]domain.LogLine{}, log.lines...)
}

// MaskSecrets hides the argument of commands that carry a secret, and the
// signature of presigned links.
func MaskSecrets(text string) string {
	upper := strings.ToUpper(strings.TrimSpace(text))
	for _, command := range []string{"PASS ", "ACCT "} {
		if strings.HasPrefix(upper, command) {
			return strings.TrimSpace(text)[:len(command)] + "****"
		}
	}
	if index := strings.Index(text, "X-Amz-Signature="); index >= 0 {
		end := strings.IndexAny(text[index:], "& ")
		if end < 0 {
			return text[:index] + "X-Amz-Signature=****"
		}
		return text[:index] + "X-Amz-Signature=****" + text[index+end:]
	}
	return text
}
