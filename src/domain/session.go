package domain

import "time"

// SessionState is where a live connection stands.
type SessionState string

// Session states.
const (
	SessionConnecting   SessionState = "connecting"
	SessionConnected    SessionState = "connected"
	SessionReconnecting SessionState = "reconnecting"
	SessionDisconnected SessionState = "disconnected"
	SessionFailed       SessionState = "failed"
)

// Session is a live connection to one server or bucket, shown as a tab.
type Session struct {
	ID             string       `json:"id"`
	ConnectionID   string       `json:"connectionId"`
	Name           string       `json:"name"`
	Protocol       Protocol     `json:"protocol"`
	Color          string       `json:"color"`
	Address        string       `json:"address"`
	State          SessionState `json:"state"`
	Security       string       `json:"security"`
	SecurityDetail string       `json:"securityDetail"`
	// Insecure marks plain FTP.
	Insecure     bool         `json:"insecure"`
	HomePath     string       `json:"homePath"`
	RemotePath   string       `json:"remotePath"`
	LocalPath    string       `json:"localPath"`
	LocalHidden  bool         `json:"localHidden"`
	Capabilities Capabilities `json:"capabilities"`
	ConnectedAt  time.Time    `json:"connectedAt"`
	FailureKind  string       `json:"failureKind"`
	// FailureMessage tells why the session failed or disconnected.
	FailureMessage string `json:"failureMessage"`
	// Quick tells the session was opened from the quick connect bar.
	Quick bool `json:"quick"`
	// TemporaryCredentials tells the S3 credentials expire on their own.
	TemporaryCredentials bool `json:"temporaryCredentials"`
	// Revision grows with every snapshot, so the interface keeps the newest
	// when an event and a call result arrive out of order.
	Revision int64 `json:"revision"`
}

// Capabilities tell the interface what to offer for a session.
type Capabilities struct {
	Permissions    bool     `json:"permissions"`
	Rename         bool     `json:"rename"`
	ServerSideCopy bool     `json:"serverSideCopy"`
	Checksums      bool     `json:"checksums"`
	ResumeUploads  bool     `json:"resumeUploads"`
	ShareLinks     bool     `json:"shareLinks"`
	StorageClasses []string `json:"storageClasses"`
	Versions       bool     `json:"versions"`
	FreeSpace      bool     `json:"freeSpace"`
	// Buckets tells the root lists buckets.
	Buckets bool `json:"buckets"`
	// Paged tells listings come in pages.
	Paged bool `json:"paged"`
	// SetModifiedTime tells the destination keeps modification times.
	SetModifiedTime bool `json:"setModifiedTime"`
	// MinutePrecision tells dates are only precise to the minute (FTP LIST).
	MinutePrecision bool `json:"minutePrecision"`
	// Metadata tells objects carry editable metadata (S3).
	Metadata bool `json:"metadata"`
}

// SavedTab is a tab restored at the next launch.
type SavedTab struct {
	ID           string `json:"id"`
	ConnectionID string `json:"connectionId"`
	QuickAddress string `json:"quickAddress"`
	Position     int    `json:"position"`
	LocalPath    string `json:"localPath"`
	RemotePath   string `json:"remotePath"`
	LocalHidden  bool   `json:"localHidden"`
	Selected     bool   `json:"selected"`
}

// LogLine is one protocol line of a session log.
type LogLine struct {
	Time time.Time `json:"time"`
	// Direction is "out" for a command, "in" for an answer, "info" for a note.
	Direction string `json:"direction"`
	Text      string `json:"text"`
}

// HistoryEntry is a past session.
type HistoryEntry struct {
	ID              string    `json:"id"`
	ConnectionID    string    `json:"connectionId"`
	Name            string    `json:"name"`
	Protocol        Protocol  `json:"protocol"`
	Address         string    `json:"address"`
	ConnectedAt     time.Time `json:"connectedAt"`
	DisconnectedAt  time.Time `json:"disconnectedAt"`
	BytesUploaded   int64     `json:"bytesUploaded"`
	BytesDownloaded int64     `json:"bytesDownloaded"`
}

// Bookmark is a saved folder on a connection, or a local folder.
type Bookmark struct {
	ID           string    `json:"id"`
	ConnectionID string    `json:"connectionId"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	Position     int       `json:"position"`
	CreatedAt    time.Time `json:"createdAt"`
}

// TrustedCertificate is a TLS certificate the user chose to trust.
type TrustedCertificate struct {
	ID                string    `json:"id"`
	Host              string    `json:"host"`
	Port              int       `json:"port"`
	FingerprintSHA256 string    `json:"fingerprintSha256"`
	Subject           string    `json:"subject"`
	ExpiresAt         time.Time `json:"expiresAt"`
	TrustedAt         time.Time `json:"trustedAt"`
}
