package sftp

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/pkg/sftp"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// promptDeadline is how long a prompt waits, should the prompter set none.
const promptDeadline = 5 * time.Minute

// errNonInteractive tells a question could not be asked: the connection
// belongs to the transfer pool, or nobody listens.
var errNonInteractive = errors.New("this connection cannot ask questions")

// ask puts a question to the user, without the handshake deadline running
// while they think.
func (connectionDialer *dialer) ask(prompt domain.Prompt) (domain.PromptAnswer, error) {
	if !connectionDialer.environment.Interactive || connectionDialer.environment.Prompts == nil {
		return domain.PromptAnswer{}, failures.Wrap(failures.KindAuthenticationFailed, "The sign-in needs an answer, but this connection cannot ask", errNonInteractive)
	}
	prompt.SessionID = connectionDialer.environment.SessionID
	now := time.Now()
	prompt.AskedAt = now
	if prompt.Deadline.IsZero() {
		prompt.Deadline = now.Add(promptDeadline)
	}
	connectionDialer.guard.pause()
	defer connectionDialer.guard.resume()
	answer, err := connectionDialer.environment.Prompts.Ask(connectionDialer.ctx, prompt)
	if err != nil {
		connectionDialer.failure = err
		return domain.PromptAnswer{}, err
	}
	return answer, nil
}

// cancelled records that the user stopped the sign-in.
func (connectionDialer *dialer) cancelled(message string) error {
	connectionDialer.failure = failures.New(failures.KindCanceled, message)
	return connectionDialer.failure
}

// handshakeFailure explains why the SSH handshake or the sign-in failed.
func (connectionDialer *dialer) handshakeFailure(err error, destination target) error {
	if connectionDialer.failure != nil {
		return connectionDialer.failure
	}
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return failure
	}
	if connectionDialer.ctx.Err() != nil {
		return failures.Wrap(failures.KindCanceled, "The connection was canceled", err)
	}
	text := err.Error()
	switch {
	case strings.Contains(text, "unable to authenticate"), strings.Contains(text, "no supported methods remain"):
		return failures.Wrap(failures.KindAuthenticationFailed,
			fmt.Sprintf("%s refused the sign-in of %s", destination.hostName, destination.user), err)
	case isTimeout(err):
		return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("%s did not answer in time", destination.hostName), err)
	case errors.Is(err, io.EOF), strings.Contains(text, "connection reset"):
		return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("%s closed the connection during the handshake", destination.hostName), err)
	}
	return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("The SSH handshake with %s failed", destination.hostName), err)
}

// unreachable explains why the TCP connection could not open.
func unreachable(destination target, err error) error {
	var dnsError *net.DNSError
	switch {
	case errors.As(err, &dnsError):
		return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("The host %s cannot be found", destination.hostName), err)
	case errors.Is(err, syscall.ECONNREFUSED):
		return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("%s refused the connection on port %d", destination.hostName, destination.port), err)
	case isTimeout(err):
		return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("%s did not answer on port %d", destination.hostName, destination.port), err)
	}
	return failures.Wrap(failures.KindUnreachable, fmt.Sprintf("%s cannot be reached", destination.hostName), err)
}

func isTimeout(err error) bool {
	var netError net.Error
	return errors.As(err, &netError) && netError.Timeout() || errors.Is(err, os.ErrDeadlineExceeded)
}

// SFTP status codes the server reports, from the SFTP draft.
const (
	statusFailure       = 4
	statusOpUnsupported = 8
)

// translate turns an SFTP error into a failure the interface knows.
func translate(err error, path string) error {
	if err == nil {
		return nil
	}
	var failure *failures.Failure
	if errors.As(err, &failure) {
		return failure
	}
	if errors.Is(err, os.ErrNotExist) {
		return failures.Wrap(failures.KindNotFound, path+" does not exist", err)
	}
	if errors.Is(err, os.ErrPermission) {
		return failures.Wrap(failures.KindPermissionDenied, "Permission denied for "+path, err)
	}
	if isConnectionLost(err) {
		return failures.Wrap(failures.KindConnectionLost, "The connection to the server dropped", err)
	}
	var status *sftp.StatusError
	if errors.As(err, &status) {
		lowered := strings.ToLower(err.Error())
		switch {
		case status.Code == statusOpUnsupported:
			return failures.Wrap(failures.KindNotSupported, "The server does not support this operation", err)
		case strings.Contains(lowered, "quota") || strings.Contains(lowered, "no space") || strings.Contains(lowered, "disk full"):
			return failures.Wrap(failures.KindNoSpace, "The server has no space left", err)
		case status.Code == statusFailure:
			// OpenSSH reports an existing name or a folder that is not
			// empty this way.
			return failures.Wrap(failures.KindConflict, "The server refused the operation on "+path+": it may already exist or not be empty", err)
		}
	}
	return fmt.Errorf("%s: %w", path, err)
}

func isConnectionLost(err error) bool {
	if errors.Is(err, sftp.ErrSSHFxConnectionLost) || errors.Is(err, sftp.ErrSSHFxNoConnection) ||
		errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	text := err.Error()
	return strings.Contains(text, "connection lost") || strings.Contains(text, "use of closed network connection")
}
