package domain

import "time"

// RemoteEdit is a remote file opened in a local editor.
type RemoteEdit struct {
	ID               string    `json:"id"`
	SessionID        string    `json:"sessionId"`
	ConnectionID     string    `json:"connectionId"`
	ConnectionName   string    `json:"connectionName"`
	RemotePath       string    `json:"remotePath"`
	LocalPath        string    `json:"localPath"`
	RemoteSize       int64     `json:"remoteSize"`
	RemoteModifiedAt time.Time `json:"remoteModifiedAt"`
	OpenedAt         time.Time `json:"openedAt"`
	LastUploadedAt   time.Time `json:"lastUploadedAt"`
	// Unsaved tells the local copy changed after its last upload.
	Unsaved   bool   `json:"unsaved"`
	Uploading bool   `json:"uploading"`
	Failure   string `json:"failure"`
}

// Notification is a message kept in the notification history.
type Notification struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	SessionID string    `json:"sessionId"`
	CreatedAt time.Time `json:"createdAt"`
	Read      bool      `json:"read"`
}

// Notification kinds.
const (
	NotificationBatchFinished = "batchFinished"
	NotificationBatchFailed   = "batchFailed"
	NotificationSessionLost   = "sessionLost"
	NotificationPromptWaiting = "promptWaiting"
)
