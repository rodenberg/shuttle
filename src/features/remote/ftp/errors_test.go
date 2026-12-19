package ftp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/textproto"
	"syscall"
	"testing"

	"shuttle/src/shared/failures"
)

func TestMapReply(t *testing.T) {
	cases := []struct {
		code     int
		message  string
		kind     operationKind
		expected failures.Kind
	}{
		{421, "Service not available, closing control connection", operationRead, failures.KindConnectionLost},
		{421, "Too many users logged in", operationRead, failures.KindTooManyConnections},
		{530, "Sorry, too many connections from your IP", operationRead, failures.KindTooManyConnections},
		{425, "Can't open data connection", operationRead, failures.KindConnectionLost},
		{426, "Connection closed; transfer aborted", operationWrite, failures.KindConnectionLost},
		{451, "Local error in processing", operationWrite, failures.KindConnectionLost},
		{450, "File busy", operationRead, failures.KindPermissionDenied},
		{452, "Insufficient storage space", operationWrite, failures.KindNoSpace},
		{530, "Login incorrect", operationRead, failures.KindAuthenticationFailed},
		{550, "No such file or directory", operationWrite, failures.KindNotFound},
		{550, "Permission denied", operationRead, failures.KindPermissionDenied},
		{550, "Disk quota exceeded", operationWrite, failures.KindNoSpace},
		{550, "Requested action not taken", operationRead, failures.KindNotFound},
		{550, "Requested action not taken", operationWrite, failures.KindPermissionDenied},
		{552, "Exceeded storage allocation", operationWrite, failures.KindNoSpace},
		{553, "File name not allowed", operationWrite, failures.KindInvalidInput},
		{500, "Unknown command", operationRead, failures.KindNotSupported},
		{502, "Command not implemented", operationRead, failures.KindNotSupported},
		{504, "Command not implemented for that parameter", operationRead, failures.KindNotSupported},
	}
	for _, current := range cases {
		err := mapError(&textproto.Error{Code: current.code, Msg: current.message}, "/file", current.kind)
		if got := failures.KindOf(err); got != current.expected {
			t.Errorf("%d %q gave %s (%v), expected %s", current.code, current.message, got, err, current.expected)
		}
	}
}

func TestMapNetworkErrors(t *testing.T) {
	networkErrors := []error{io.EOF, io.ErrUnexpectedEOF, syscall.ECONNRESET, net.ErrClosed, &net.OpError{Op: "read", Err: syscall.ECONNRESET}}
	for _, err := range networkErrors {
		if got := failures.KindOf(mapError(err, "/file", operationRead)); got != failures.KindConnectionLost {
			t.Errorf("%v mid-operation gave %s", err, got)
		}
	}
	refused := &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
	if got := failures.KindOf(mapDialError(refused, "127.0.0.1:21")); got != failures.KindUnreachable {
		t.Errorf("a refused dial gave %s", got)
	}
	if got := failures.KindOf(mapDialError(context.DeadlineExceeded, "127.0.0.1:21")); got != failures.KindUnreachable {
		t.Errorf("a timed out dial gave %s", got)
	}
	if got := failures.KindOf(mapError(context.Canceled, "/file", operationRead)); got != failures.KindCanceled {
		t.Errorf("a canceled context gave %s", got)
	}
}

func TestMapErrorKeepsFailures(t *testing.T) {
	original := failures.New(failures.KindNoAnswer, "nobody answered")
	if err := mapError(original, "/file", operationRead); !errors.Is(err, original) {
		t.Fatalf("a failure was changed into %v", err)
	}
	if mapError(nil, "/file", operationRead) != nil {
		t.Fatal("nil was mapped to an error")
	}
}

func TestTooManyConnectionsAtSignIn(t *testing.T) {
	if !isTooMany(&textproto.Error{Code: 421, Msg: "go away"}) || !isTooMany(&textproto.Error{Code: 530, Msg: "Too many users"}) {
		t.Fatal("too many connections not recognized")
	}
	if isTooMany(&textproto.Error{Code: 530, Msg: "Login incorrect"}) {
		t.Fatal("a refused password was read as too many connections")
	}
}
