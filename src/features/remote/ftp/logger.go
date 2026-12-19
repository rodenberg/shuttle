package ftp

import (
	"regexp"
	"strings"
	"sync"

	"shuttle/src/features/remote"
)

const maskedPassword = "PASS ****"

var (
	// replyLine is a reply of the server: three digits, then a space or a
	// hyphen for multi-line replies.
	replyLine = regexp.MustCompile(`^\d{3}([ -]|$)`)
	// commandLine is a command the client sends: a short upper case verb.
	commandLine = regexp.MustCompile(`^[A-Z]{3,4}( |$)`)
)

// protocolLogger receives everything the library writes and reads on the
// control connection, through its debug output, and while a listing runs
// also the lines of the data connection. It sorts lines into commands,
// replies and listing lines, masks the password and forwards to the
// session log. The library writes it from the goroutine of the operation in
// progress; the operation lock keeps that to one at a time.
type protocolLogger struct {
	mutex   sync.Mutex
	log     remote.Logger
	pending strings.Builder
	// capturing collects the lines of a listing instead of logging them.
	capturing bool
	captured  []string
	// banner keeps the greeting of the server.
	banner        []string
	bannerDone    bool
	welcomeFinish bool
}

func newProtocolLogger(log remote.Logger) *protocolLogger {
	if log == nil {
		log = remote.DiscardLogger{}
	}
	return &protocolLogger{log: log}
}

// Write splits the bytes into lines and handles each.
func (logger *protocolLogger) Write(data []byte) (int, error) {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.pending.Write(data)
	text := logger.pending.String()
	for {
		end := strings.IndexByte(text, '\n')
		if end < 0 {
			break
		}
		logger.handle(strings.TrimRight(text[:end], "\r"))
		text = text[end+1:]
	}
	logger.pending.Reset()
	logger.pending.WriteString(text)
	return len(data), nil
}

func (logger *protocolLogger) handle(line string) {
	if line == "" {
		return
	}
	isReply := replyLine.MatchString(line) || (strings.HasPrefix(line, " ") && !logger.capturing)
	switch {
	case isReply:
		logger.recordBanner(line)
		logger.log.Log(remote.LogIn, line)
	case commandLine.MatchString(line) && !strings.Contains(firstWord(line), "="):
		logger.bannerDone = true
		logger.log.Log(remote.LogOut, maskSecrets(line))
	case logger.capturing:
		logger.captured = append(logger.captured, line)
	default:
		logger.log.Log(remote.LogIn, line)
	}
}

func (logger *protocolLogger) recordBanner(line string) {
	if logger.bannerDone {
		return
	}
	if strings.HasPrefix(line, "220") {
		text := strings.TrimSpace(strings.TrimLeft(line[3:], " -"))
		if text != "" {
			logger.banner = append(logger.banner, text)
		}
	}
}

// info logs a note of the adapter itself.
func (logger *protocolLogger) info(text string) {
	logger.log.Log(remote.LogInfo, text)
}

// startCapture collects listing lines until stopCapture.
func (logger *protocolLogger) startCapture() {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.capturing = true
	logger.captured = nil
}

// stopCapture returns the listing lines collected.
func (logger *protocolLogger) stopCapture() []string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	logger.capturing = false
	captured := logger.captured
	logger.captured = nil
	return captured
}

// bannerText returns what the server said when the connection opened.
func (logger *protocolLogger) bannerText() string {
	logger.mutex.Lock()
	defer logger.mutex.Unlock()
	return strings.Join(logger.banner, "\n")
}

// maskSecrets hides the password of a PASS command.
func maskSecrets(line string) string {
	if strings.HasPrefix(strings.ToUpper(line), "PASS") {
		return maskedPassword
	}
	return line
}

func firstWord(line string) string {
	if space := strings.IndexByte(line, ' '); space >= 0 {
		return line[:space]
	}
	return line
}
