package domain

import "time"

// Prompt kinds.
const (
	PromptHostKey         = "hostKey"
	PromptChangedHostKey  = "changedHostKey"
	PromptCertificate     = "certificate"
	PromptSecret          = "secret"
	PromptCode            = "code"
	PromptConflict        = "conflict"
	PromptPlainConnection = "plainConnection"
	PromptRemoteChanged   = "remoteChanged"
	PromptUploadOnSave    = "uploadOnSave"
)

// Prompt choices.
const (
	ChoiceCancel         = "cancel"
	ChoiceConnectOnce    = "connectOnce"
	ChoiceTrust          = "trust"
	ChoiceReplace        = "replace"
	ChoiceContinue       = "continue"
	ChoiceConnectPlain   = "connectPlain"
	ChoiceOverwrite      = "overwrite"
	ChoiceKeepMineAsCopy = "keepMineAsCopy"
	ChoiceUploadAlways   = "always"
	ChoiceUploadOnce     = "once"
	ChoiceUploadNever    = "never"
)

// Prompt is a question the backend asks while it works.
type Prompt struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	SessionID string            `json:"sessionId"`
	Title     string            `json:"title"`
	Message   string            `json:"message"`
	Details   map[string]string `json:"details"`
	Choices   []string          `json:"choices"`
	// Remaining counts the other files of the batch a conflict answer can
	// apply to.
	Remaining int       `json:"remaining"`
	AskedAt   time.Time `json:"askedAt"`
	Deadline  time.Time `json:"deadline"`
}

// PromptAnswer is what the user answered.
type PromptAnswer struct {
	Choice string `json:"choice"`
	// Value is the typed secret or code.
	Value string `json:"value"`
	// Remember keeps the secret in the Keychain.
	Remember bool `json:"remember"`
	// ApplyToAll applies a conflict choice to the rest of the batch.
	ApplyToAll bool `json:"applyToAll"`
}
