package domain

// Event names, forwarded to the frontend under the same name.
const (
	EventConnectionsChanged   = "connections:changed"
	EventSessionChanged       = "session:changed"
	EventSessionClosed        = "session:closed"
	EventListingChanged       = "listing:changed"
	EventPromptRequested      = "prompt:requested"
	EventPromptResolved       = "prompt:resolved"
	EventTransfersProgress    = "transfers:progress"
	EventTransferChanged      = "transfer:changed"
	EventTransfersSummary     = "transfers:summary"
	EventBatchFinished        = "batch:finished"
	EventEditsChanged         = "edits:changed"
	EventOperationProgress    = "operation:progress"
	EventThemesChanged        = "themes:changed"
	EventNotificationsChanged = "notifications:changed"
	EventNotificationOpened   = "notification:opened"
	EventBookmarksChanged     = "bookmarks:changed"
	EventHistoryChanged       = "history:changed"
	EventFilesDropped         = "files:dropped"
	EventDragOutMoved         = "dragout:moved"
	EventDragOutEnded         = "dragout:ended"
	EventSessionLog           = "session:log"
)

// ConnectionsChangedEvent tells a connection or folder changed.
type ConnectionsChangedEvent struct{}

// SessionClosedEvent tells a session is gone.
type SessionClosedEvent struct {
	SessionID string `json:"sessionId"`
}

// ListingChangedEvent tells the app changed a folder.
type ListingChangedEvent struct {
	SessionID string `json:"sessionId"`
	// SessionID empty means the local disk.
	Path string `json:"path"`
}

// PromptResolvedEvent tells a prompt was answered or canceled.
type PromptResolvedEvent struct {
	PromptID string `json:"promptId"`
}

// TransfersProgressEvent carries the progress of every active transfer.
type TransfersProgressEvent struct {
	Transfers []TransferProgress `json:"transfers"`
}

// BatchFinishedEvent tells the last transfer of a batch ended.
type BatchFinishedEvent struct {
	BatchID        string `json:"batchId"`
	ConnectionName string `json:"connectionName"`
	Direction      string `json:"direction"`
	Finished       int    `json:"finished"`
	Failed         int    `json:"failed"`
	Skipped        int    `json:"skipped"`
}

// EditsChangedEvent tells a watched file was added, uploaded or dropped.
type EditsChangedEvent struct{}

// OperationProgressEvent is the progress of a long operation.
type OperationProgressEvent struct {
	OperationID string `json:"operationId"`
	SessionID   string `json:"sessionId"`
	Title       string `json:"title"`
	Done        int    `json:"done"`
	Total       int    `json:"total"`
	Finished    bool   `json:"finished"`
	Failure     string `json:"failure"`
}

// ThemesChangedEvent tells the theme list changed.
type ThemesChangedEvent struct{}

// NotificationsChangedEvent tells the notification history changed.
type NotificationsChangedEvent struct{}

// NotificationOpenedEvent tells the user clicked a notification.
type NotificationOpenedEvent struct {
	SessionID string `json:"sessionId"`
}

// BookmarksChangedEvent tells a bookmark was added, removed or moved.
type BookmarksChangedEvent struct{}

// HistoryChangedEvent tells the history changed.
type HistoryChangedEvent struct{}

// FilesDroppedEvent tells files from the system were dropped on a pane.
type FilesDroppedEvent struct {
	SessionID string   `json:"sessionId"`
	Target    string   `json:"target"`
	Folder    string   `json:"folder"`
	Paths     []string `json:"paths"`
}

// SessionLogEvent carries new protocol lines of a session.
type SessionLogEvent struct {
	SessionID string    `json:"sessionId"`
	Lines     []LogLine `json:"lines"`
}

// DragOutEvent tells where a drag that left a pane is, in page coordinates.
type DragOutEvent struct {
	DragID string  `json:"dragId"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	// Inside tells the pointer is over the window.
	Inside bool `json:"inside"`
	// Dropped tells the drag ended with a drop on the window.
	Dropped bool `json:"dropped"`
	// Copy tells the Option key was down at the drop.
	Copy bool `json:"copy"`
}
