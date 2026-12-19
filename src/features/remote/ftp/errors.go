package ftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strings"
	"syscall"

	"shuttle/src/shared/failures"
)

// FTP reply codes the adapter reacts to.
const (
	replyServiceNotAvailable  = 421
	replyCannotOpenData       = 425
	replyTransferAborted      = 426
	replyFileBusy             = 450
	replyLocalError           = 451
	replyInsufficientStorage  = 452
	replyCommandUnknown       = 500
	replyBadArguments         = 501
	replyNotImplemented       = 502
	replyParameterUnsupported = 504
	replyNotLoggedIn          = 530
	replyFileUnavailable      = 550
	replyExceededStorage      = 552
	replyBadFileName          = 553
)

// operationKind tells the error mapping whether a vague "550" more likely
// means a missing file (reads) or a refusal (writes).
type operationKind int

const (
	operationRead operationKind = iota
	operationWrite
)

var (
	notFoundWords         = []string{"no such", "not found", "does not exist", "doesn't exist", "cannot find", "can't find", "not exist"}
	permissionWords       = []string{"permission", "denied", "not permitted", "access", "forbidden", "not allowed"}
	tooManyWords          = []string{"too many", "maximum number", "connection limit", "max connections", "max clients"}
	noSpaceWords          = []string{"quota", "disk full", "no space", "insufficient"}
	errNoConnectionAnswer = errors.New("the connection is closed")
)

// replyOf returns the FTP reply inside an error.
func replyOf(err error) (*textproto.Error, bool) {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		return reply, true
	}
	return nil, false
}

func containsAny(text string, words []string) bool {
	lowered := strings.ToLower(text)
	for _, word := range words {
		if strings.Contains(lowered, word) {
			return true
		}
	}
	return false
}

// mapError turns an error of the library or the network into a typed
// failure meant for the user.
func mapError(err error, path string, kind operationKind) error {
	if err == nil {
		return nil
	}
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return failures.Wrap(failures.KindCanceled, "The operation was canceled", err)
	}
	if reply, found := replyOf(err); found {
		return mapReply(reply, path, kind)
	}
	if isNetworkError(err) {
		return failures.Wrap(failures.KindConnectionLost, "The connection to the server dropped", err)
	}
	return fmt.Errorf("%s: %w", path, err)
}

func mapReply(reply *textproto.Error, path string, kind operationKind) error {
	message := strings.TrimSpace(reply.Msg)
	if containsAny(message, tooManyWords) {
		return failures.Wrap(failures.KindTooManyConnections, "The server allows no more connections: "+message, reply)
	}
	switch reply.Code {
	case replyServiceNotAvailable:
		return failures.Wrap(failures.KindConnectionLost, "The server closed the connection: "+message, reply)
	case replyNotLoggedIn:
		return failures.Wrap(failures.KindAuthenticationFailed, "The server refused the sign in: "+message, reply)
	case replyExceededStorage, replyInsufficientStorage:
		return failures.Wrap(failures.KindNoSpace, "The server has no space left: "+message, reply)
	case replyBadFileName:
		return failures.Wrap(failures.KindInvalidInput, fmt.Sprintf("The server does not allow the name %s: %s", path, message), reply)
	case replyCannotOpenData, replyTransferAborted, replyLocalError:
		return failures.Wrap(failures.KindConnectionLost, "The transfer was interrupted: "+message, reply)
	case replyFileBusy:
		return failures.Wrap(failures.KindPermissionDenied, fmt.Sprintf("%s is not available: %s", path, message), reply)
	case replyCommandUnknown, replyNotImplemented, replyParameterUnsupported:
		return failures.Wrap(failures.KindNotSupported, "The server does not support this: "+message, reply)
	case replyFileUnavailable:
		switch {
		case containsAny(message, noSpaceWords):
			return failures.Wrap(failures.KindNoSpace, "The server has no space left: "+message, reply)
		case containsAny(message, notFoundWords):
			return failures.Wrap(failures.KindNotFound, fmt.Sprintf("%s does not exist", path), reply)
		case containsAny(message, permissionWords):
			return failures.Wrap(failures.KindPermissionDenied, fmt.Sprintf("Permission denied for %s: %s", path, message), reply)
		case kind == operationRead:
			return failures.Wrap(failures.KindNotFound, fmt.Sprintf("%s does not exist: %s", path, message), reply)
		default:
			return failures.Wrap(failures.KindPermissionDenied, fmt.Sprintf("The server refused the operation on %s: %s", path, message), reply)
		}
	}
	return fmt.Errorf("%s: server answered %d %s: %w", path, reply.Code, message, reply)
}

// mapDialError maps an error met while connecting.
func mapDialError(err error, address string) error {
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return failures.Wrap(failures.KindCanceled, "The connection was canceled", err)
	}
	if reply, found := replyOf(err); found {
		return mapReply(reply, address, operationRead)
	}
	if isNetworkError(err) || errors.Is(err, context.DeadlineExceeded) {
		return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("Could not reach %s: %v", address, err), err)
	}
	return fmt.Errorf("connecting to %s: %w", address, err)
}

func isNetworkError(err error) bool {
	var networkError net.Error
	return errors.As(err, &networkError) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.ErrClosedPipe) ||
		errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, errNoConnectionAnswer)
}
