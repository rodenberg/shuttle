// Package failures defines errors the frontend reacts to by cause. A Failure
// serialises its kind in the error message so the frontend can read it from a
// rejected binding call.
package failures

import (
	"encoding/json"
	"errors"
)

// Kind identifies the cause of a failure.
type Kind string

// Failure kinds the frontend knows.
const (
	KindNotFound     Kind = "notFound"
	KindInvalidInput Kind = "invalidInput"
	KindConflict     Kind = "conflict"
	// KindDenied is an action the user refused.
	KindDenied Kind = "denied"
	// KindAuthenticationFailed is a wrong password, a refused key or a bad
	// access key.
	KindAuthenticationFailed Kind = "authenticationFailed"
	// KindHostKeyChanged is a host key that differs from the saved one.
	KindHostKeyChanged Kind = "hostKeyChanged"
	// KindCertificateUntrusted is a TLS certificate the user did not trust.
	KindCertificateUntrusted Kind = "certificateUntrusted"
	// KindUnreachable is a name that does not resolve, a refused or timed
	// out connection.
	KindUnreachable Kind = "unreachable"
	// KindPermissionDenied is an operation the server refused.
	KindPermissionDenied Kind = "permissionDenied"
	// KindNoSpace is a full disk or a reached quota.
	KindNoSpace Kind = "noSpace"
	// KindConnectionLost is a connection dropped in the middle.
	KindConnectionLost Kind = "connectionLost"
	// KindTooManyConnections is a server that limits connections.
	KindTooManyConnections Kind = "tooManyConnections"
	// KindExpiredCredentials is an SSO sign-in or session token that ran out.
	KindExpiredCredentials Kind = "expiredCredentials"
	// KindNotSupported is something the server or provider cannot do.
	KindNotSupported Kind = "notSupported"
	// KindVerificationFailed is a size or checksum mismatch.
	KindVerificationFailed Kind = "verificationFailed"
	// KindNotEncrypted is an FTP server that does not offer TLS.
	KindNotEncrypted Kind = "notEncrypted"
	// KindCanceled is an operation the user stopped.
	KindCanceled Kind = "canceled"
	// KindNoAnswer is a prompt nobody answered in time.
	KindNoAnswer Kind = "noAnswer"
)

// Failure is an error with a kind and a message meant for the user.
type Failure struct {
	Kind    Kind   `json:"kind"`
	Message string `json:"message"`
	cause   error
}

// New returns a failure without an underlying cause.
func New(kind Kind, message string) *Failure {
	return &Failure{Kind: kind, Message: message}
}

// Wrap returns a failure that keeps its cause for logs and errors.Is.
func Wrap(kind Kind, message string, cause error) *Failure {
	return &Failure{Kind: kind, Message: message, cause: cause}
}

// Error returns the failure as JSON, which the frontend parses.
func (failure *Failure) Error() string {
	encoded, err := json.Marshal(failure)
	if err != nil {
		return failure.Message
	}
	return string(encoded)
}

// Unwrap returns the underlying cause.
func (failure *Failure) Unwrap() error {
	return failure.cause
}

// Is reports whether err is a failure of the given kind.
func Is(err error, kind Kind) bool {
	var failure *Failure
	return errors.As(err, &failure) && failure.Kind == kind
}

// KindOf returns the kind of a failure, or an empty kind for another error.
func KindOf(err error) Kind {
	var failure *Failure
	if errors.As(err, &failure) {
		return failure.Kind
	}
	return ""
}

// MessageOf returns the message meant for the user: the failure message, or
// the error text.
func MessageOf(err error) string {
	var failure *Failure
	if errors.As(err, &failure) {
		return failure.Message
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

// Permanent reports whether retrying the same operation cannot help.
func Permanent(err error) bool {
	switch KindOf(err) {
	case KindPermissionDenied, KindNoSpace, KindNotFound, KindInvalidInput,
		KindAuthenticationFailed, KindHostKeyChanged, KindCertificateUntrusted,
		KindNotSupported, KindCanceled, KindDenied, KindExpiredCredentials, KindNotEncrypted:
		return true
	}
	return false
}
