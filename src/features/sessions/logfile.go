package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"shuttle/src/domain"
)

const (
	maximumLogFileBytes = 10 * 1024 * 1024
	keptLogFiles        = 7
	logFileMode         = 0o600
	logDirectoryMode    = 0o700
)

// logFile appends protocol lines to logs/<date>.log when the user asked for
// it, capped at 10 MB per file and 7 files.
type logFile struct {
	directory string
	enabled   func() bool

	mutex sync.Mutex
}

func newLogFile(directory string, enabled func() bool) *logFile {
	return &logFile{directory: directory, enabled: enabled}
}

func (file *logFile) write(sessionID string, line domain.LogLine) {
	if file == nil || file.directory == "" || !file.enabled() {
		return
	}
	file.mutex.Lock()
	defer file.mutex.Unlock()
	if err := os.MkdirAll(file.directory, logDirectoryMode); err != nil {
		return
	}
	path := filepath.Join(file.directory, line.Time.Format("2006-01-02")+".log")
	if information, err := os.Stat(path); err == nil && information.Size() > maximumLogFileBytes {
		return
	}
	handle, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, logFileMode)
	if err != nil {
		return
	}
	defer handle.Close()
	fmt.Fprintf(handle, "%s %s %-4s %s\n", line.Time.Format("15:04:05.000"), shortIdentifier(sessionID), line.Direction, line.Text)
	file.prune()
}

// prune keeps the newest log files only.
func (file *logFile) prune() {
	matches, err := filepath.Glob(filepath.Join(file.directory, "*.log"))
	if err != nil || len(matches) <= keptLogFiles {
		return
	}
	sort.Strings(matches)
	for _, old := range matches[:len(matches)-keptLogFiles] {
		_ = os.Remove(old)
	}
}

func shortIdentifier(identifier string) string {
	const shortLength = 8
	if len(identifier) > shortLength {
		return identifier[:shortLength]
	}
	return identifier
}
