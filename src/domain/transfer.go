package domain

import "time"

// Transfer directions.
const (
	DirectionUpload   = "upload"
	DirectionDownload = "download"
	DirectionCopy     = "copy"
)

// Transfer statuses.
const (
	TransferQueued   = "queued"
	TransferActive   = "active"
	TransferPaused   = "paused"
	TransferFinished = "finished"
	TransferFailed   = "failed"
	TransferCanceled = "canceled"
	TransferSkipped  = "skipped"
)

// Conflict policies, for a file that already exists at the destination.
const (
	ConflictAsk                    = "ask"
	ConflictOverwrite              = "overwrite"
	ConflictOverwriteIfNewer       = "overwriteIfNewer"
	ConflictOverwriteIfSizeDiffers = "overwriteIfSizeDiffers"
	ConflictResume                 = "resume"
	ConflictKeepBoth               = "keepBoth"
	ConflictSkip                   = "skip"
)

// ConflictPolicies lists every policy, for validation.
var ConflictPolicies = []string{
	ConflictAsk, ConflictOverwrite, ConflictOverwriteIfNewer, ConflictOverwriteIfSizeDiffers,
	ConflictResume, ConflictKeepBoth, ConflictSkip,
}

// Batch origins.
const (
	OriginDrag    = "drag"
	OriginCommand = "command"
	OriginSync    = "sync"
	OriginEdit    = "edit"
)

// Verification results.
const (
	VerificationSize     = "size"
	VerificationChecksum = "checksum"
)

// Transfer is one file going up or down.
type Transfer struct {
	ID               string    `json:"id"`
	BatchID          string    `json:"batchId"`
	ConnectionID     string    `json:"connectionId"`
	SessionID        string    `json:"sessionId"`
	ConnectionName   string    `json:"connectionName"`
	Direction        string    `json:"direction"`
	LocalPath        string    `json:"localPath"`
	RemotePath       string    `json:"remotePath"`
	SizeBytes        int64     `json:"sizeBytes"`
	TransferredBytes int64     `json:"transferredBytes"`
	Status           string    `json:"status"`
	Attempts         int       `json:"attempts"`
	Verification     string    `json:"verification"`
	FailureKind      string    `json:"failureKind"`
	FailureMessage   string    `json:"failureMessage"`
	FailureDetail    string    `json:"failureDetail"`
	CanResume        bool      `json:"canResume"`
	Position         int       `json:"position"`
	QueuedAt         time.Time `json:"queuedAt"`
	StartedAt        time.Time `json:"startedAt"`
	FinishedAt       time.Time `json:"finishedAt"`
}

// TransferProgress is the live progress of one active transfer.
type TransferProgress struct {
	ID               string  `json:"id"`
	TransferredBytes int64   `json:"transferredBytes"`
	BytesPerSecond   float64 `json:"bytesPerSecond"`
}

// TransferSummary counts the queue for the status bar.
type TransferSummary struct {
	Active                 int     `json:"active"`
	Queued                 int     `json:"queued"`
	Paused                 int     `json:"paused"`
	Failed                 int     `json:"failed"`
	Finished               int     `json:"finished"`
	UploadBytesPerSecond   float64 `json:"uploadBytesPerSecond"`
	DownloadBytesPerSecond float64 `json:"downloadBytesPerSecond"`
	// Restored counts the transfers brought back paused from last time.
	Restored int `json:"restored"`
}

// TransferFilter picks the transfers of one tab of the panel.
type TransferFilter struct {
	// Statuses to include; empty includes all.
	Statuses []string `json:"statuses"`
	Limit    int      `json:"limit"`
}
