// Package ftp is the FTP and FTPS adapter: explicit TLS by default, implicit
// TLS on request, plain FTP only after the user agreed. It is built on
// github.com/jlaffaye/ftp.
package ftp

import (
	"context"
	"errors"
	"net"
	"strconv"
	"time"

	ftplibrary "github.com/jlaffaye/ftp"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

const (
	defaultTimeout     = 30 * time.Second
	anonymousUser      = "anonymous"
	anonymousPassword  = "anonymous@"
	plainMessage       = "This server does not offer TLS. Your password and files would travel unprotected."
	notEncryptedReason = "This server does not offer TLS"
	// maximumDialAttempts bounds the reconnections a dial makes after the
	// user answered a prompt: a certificate, plain FTP, a password.
	maximumDialAttempts = 5
)

// dialState is what the attempts of one dial learn from the user.
type dialState struct {
	plain           bool
	password        string
	passwordKnown   bool
	passwordRefused bool
}

// Dial opens an FTP connection and signs in, asking the user through
// prompts when a certificate, plain FTP or a password needs a decision.
func Dial(ctx context.Context, connection domain.Connection, environment remote.Environment) (remote.FileSystem, error) {
	connection = connection.WithDefaults()
	options := *connection.FTP
	encoding, err := newNameEncoding(options.Encoding)
	if err != nil {
		return nil, err
	}
	timeout := environment.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	port := connection.EffectivePort()
	address := net.JoinHostPort(connection.Host, strconv.Itoa(port))
	verifier := newCertificateVerifier(connection.Host, port, options.TrustSystemCertificates, environment.Certificates)
	state := dialState{plain: options.Encryption == domain.FTPEncryptionNone}

	for attempt := 0; attempt < maximumDialAttempts; attempt++ {
		logger := newProtocolLogger(environment.Log)
		fileSystem, err := attemptDial(ctx, connection, environment, dialAttempt{
			address: address, timeout: timeout, verifier: verifier, logger: logger, encoding: encoding, state: &state,
		})
		if err == nil {
			return fileSystem, nil
		}
		retry, final := recoverFromFailure(ctx, err, connection, environment, verifier, &state, logger)
		if !retry {
			return nil, final
		}
	}
	return nil, failures.New(failures.KindAuthenticationFailed, "Could not sign in to "+connection.Host)
}

// dialAttempt holds what one connection attempt uses.
type dialAttempt struct {
	address  string
	timeout  time.Duration
	verifier *certificateVerifier
	logger   *protocolLogger
	encoding *nameEncoding
	state    *dialState
}

// signInRefused marks a login the server refused, so the dialer can ask
// for the password again.
type signInRefused struct{ cause error }

func (refused *signInRefused) Error() string { return refused.cause.Error() }
func (refused *signInRefused) Unwrap() error { return refused.cause }

// tlsRefused marks a server that answered AUTH TLS with an error.
type tlsRefused struct{ cause error }

func (refused *tlsRefused) Error() string { return refused.cause.Error() }
func (refused *tlsRefused) Unwrap() error { return refused.cause }

func attemptDial(ctx context.Context, connection domain.Connection, environment remote.Environment, attempt dialAttempt) (*FileSystem, error) {
	encryption := connection.FTP.Encryption
	if attempt.state.plain {
		encryption = domain.FTPEncryptionNone
	}
	dialContext, cancel := context.WithTimeout(ctx, attempt.timeout)
	defer cancel()
	options := []ftplibrary.DialOption{
		ftplibrary.DialWithContext(dialContext),
		ftplibrary.DialWithTimeout(attempt.timeout),
		ftplibrary.DialWithShutTimeout(attempt.timeout),
		ftplibrary.DialWithDebugOutput(attempt.logger),
		ftplibrary.DialWithDisabledUTF8(attempt.encoding != nil),
	}
	tlsConfiguration := attempt.verifier.tlsConfiguration()
	dialer := &connectionDialer{ctx: dialContext, timeout: attempt.timeout, tlsConfig: tlsConfiguration, environment: environment}
	switch encryption {
	case domain.FTPEncryptionImplicit:
		dialer.implicit, dialer.protectData = true, true
		// The configuration still tells the library to send PBSZ and PROT.
		options = append(options, ftplibrary.DialWithTLS(tlsConfiguration))
	case domain.FTPEncryptionNone:
	default:
		dialer.protectData = true
		options = append(options, ftplibrary.DialWithExplicitTLS(tlsConfiguration))
	}
	options = append(options, ftplibrary.DialWithDialFunc(dialer.dial))

	attempt.logger.info("Connecting to " + attempt.address)
	serverConnection, err := ftplibrary.Dial(attempt.address, options...)
	if err != nil {
		if _, isReply := replyOf(err); isReply && encryption == domain.FTPEncryptionExplicit && !isTooMany(err) {
			attempt.logger.info("The server refused AUTH TLS")
			return nil, &tlsRefused{cause: err}
		}
		return nil, err
	}
	if encryption == domain.FTPEncryptionExplicit {
		// The TLS handshake waits for the first command: NOOP runs it now,
		// so the certificate is settled before any password is asked or
		// sent. Its reply, often "530 log in first", does not matter.
		if err := serverConnection.NoOp(); err != nil {
			if _, isReply := replyOf(err); !isReply {
				_ = serverConnection.Quit()
				return nil, err
			}
		}
	}

	user, password, err := credentials(ctx, connection, environment, attempt.state)
	if err != nil {
		_ = serverConnection.Quit()
		return nil, err
	}
	if err := serverConnection.Login(user, password); err != nil {
		_ = serverConnection.Quit()
		if reply, isReply := replyOf(err); isReply && reply.Code == replyNotLoggedIn && !isTooMany(err) {
			return nil, &signInRefused{cause: err}
		}
		return nil, err
	}
	attempt.logger.info("Signed in as " + user)
	return newFileSystem(serverConnection, user, encryption, attempt), nil
}

func isTooMany(err error) bool {
	reply, isReply := replyOf(err)
	return isReply && (reply.Code == replyServiceNotAvailable || containsAny(reply.Msg, tooManyWords))
}

// credentials returns the user and the password to sign in with, asking
// for the password when none is known.
func credentials(ctx context.Context, connection domain.Connection, environment remote.Environment, state *dialState) (string, string, error) {
	if connection.Authentication == domain.AuthenticationAnonymous {
		return anonymousUser, anonymousPassword, nil
	}
	user := connection.User
	if user == "" {
		user = anonymousUser
	}
	if state.passwordKnown {
		return user, state.password, nil
	}
	if environment.Secrets != nil {
		if password, found := environment.Secrets.Secret(domain.SecretPassword); found {
			state.password, state.passwordKnown = password, true
			return user, password, nil
		}
	}
	if user == anonymousUser {
		state.password, state.passwordKnown = anonymousPassword, true
		return user, anonymousPassword, nil
	}
	password, err := askPassword(ctx, connection, environment, user, "")
	if err != nil {
		return "", "", err
	}
	state.password, state.passwordKnown = password, true
	return user, password, nil
}

// recoverFromFailure decides, after a failed attempt, whether asking the user lets a
// new attempt succeed. It returns the error to give up with otherwise.
func recoverFromFailure(ctx context.Context, err error, connection domain.Connection, environment remote.Environment, verifier *certificateVerifier, state *dialState, logger *protocolLogger) (bool, error) {
	address := net.JoinHostPort(connection.Host, strconv.Itoa(connection.EffectivePort()))
	if problem := verifier.takePending(); problem != nil {
		return decideCertificate(ctx, connection, environment, verifier, problem, logger)
	}
	var refusedTLS *tlsRefused
	if errors.As(err, &refusedTLS) {
		return decidePlain(ctx, connection, environment, state)
	}
	var refusedSignIn *signInRefused
	if errors.As(err, &refusedSignIn) {
		if !interactive(environment) || connection.Authentication == domain.AuthenticationAnonymous || state.passwordRefused {
			return false, failures.Wrap(failures.KindAuthenticationFailed, "The server refused the user name or password", err)
		}
		password, askErr := askPassword(ctx, connection, environment, connection.User, "The server refused the password. Type it again.")
		if askErr != nil {
			return false, askErr
		}
		state.password, state.passwordKnown, state.passwordRefused = password, true, true
		return true, nil
	}
	return false, mapDialError(err, address)
}

func decideCertificate(ctx context.Context, connection domain.Connection, environment remote.Environment, verifier *certificateVerifier, problem *certificateProblem, logger *protocolLogger) (bool, error) {
	untrusted := failures.New(failures.KindCertificateUntrusted, "The certificate of "+connection.Host+" is not trusted: "+problem.Problem)
	logger.info("Certificate not trusted: " + problem.Problem)
	if !interactive(environment) {
		return false, untrusted
	}
	port := connection.EffectivePort()
	answer, err := environment.Prompts.Ask(ctx, domain.Prompt{
		ID:        domain.NewIdentifier(),
		Kind:      domain.PromptCertificate,
		SessionID: environment.SessionID,
		Title:     "Check the certificate of " + connection.Host,
		Message:   "The server's certificate could not be verified: " + problem.Problem + ".",
		Details: map[string]string{
			"host":              connection.Host,
			"port":              strconv.Itoa(port),
			"subject":           problem.Subject,
			"issuer":            problem.Issuer,
			"validFrom":         problem.ValidFrom.UTC().Format(time.RFC3339),
			"validUntil":        problem.ValidUntil.UTC().Format(time.RFC3339),
			"fingerprintSha256": problem.Fingerprint,
			"problem":           problem.Problem,
		},
		Choices: []string{domain.ChoiceCancel, domain.ChoiceConnectOnce, domain.ChoiceTrust},
		AskedAt: time.Now(),
	})
	if err != nil {
		return false, err
	}
	switch answer.Choice {
	case domain.ChoiceTrust:
		if environment.Certificates != nil {
			if err := environment.Certificates.Trust(domain.TrustedCertificate{
				ID: domain.NewIdentifier(), Host: connection.Host, Port: port, FingerprintSHA256: problem.Fingerprint,
				Subject: problem.Subject, ExpiresAt: problem.ValidUntil, TrustedAt: time.Now(),
			}); err != nil {
				return false, err
			}
		}
		verifier.accept(problem.Fingerprint)
		return true, nil
	case domain.ChoiceConnectOnce:
		verifier.accept(problem.Fingerprint)
		return true, nil
	}
	return false, untrusted
}

func decidePlain(ctx context.Context, connection domain.Connection, environment remote.Environment, state *dialState) (bool, error) {
	notEncrypted := failures.New(failures.KindNotEncrypted, notEncryptedReason)
	if !interactive(environment) {
		return false, notEncrypted
	}
	answer, err := environment.Prompts.Ask(ctx, domain.Prompt{
		ID:        domain.NewIdentifier(),
		Kind:      domain.PromptPlainConnection,
		SessionID: environment.SessionID,
		Title:     notEncryptedReason,
		Message:   plainMessage,
		Details:   map[string]string{"host": connection.Host, "port": strconv.Itoa(connection.EffectivePort())},
		Choices:   []string{domain.ChoiceCancel, domain.ChoiceConnectPlain},
		AskedAt:   time.Now(),
	})
	if err != nil {
		return false, err
	}
	if answer.Choice != domain.ChoiceConnectPlain {
		return false, notEncrypted
	}
	state.plain = true
	return true, nil
}

func askPassword(ctx context.Context, connection domain.Connection, environment remote.Environment, user string, message string) (string, error) {
	if !interactive(environment) {
		return "", failures.New(failures.KindAuthenticationFailed, "No password is saved for "+connection.Name)
	}
	if message == "" {
		message = "Type the password of " + user + " on " + connection.Host + "."
	}
	answer, err := environment.Prompts.Ask(ctx, domain.Prompt{
		ID:        domain.NewIdentifier(),
		Kind:      domain.PromptSecret,
		SessionID: environment.SessionID,
		Title:     "Password for " + connection.Host,
		Message:   message,
		Details:   map[string]string{"purpose": domain.SecretPassword, "host": connection.Host, "user": user},
		Choices:   []string{domain.ChoiceCancel, domain.ChoiceContinue},
		AskedAt:   time.Now(),
	})
	if err != nil {
		return "", err
	}
	if answer.Choice != domain.ChoiceContinue {
		return "", failures.New(failures.KindCanceled, "Signing in was canceled")
	}
	if environment.Secrets != nil {
		environment.Secrets.Remember(domain.SecretPassword, answer.Value, answer.Remember)
	}
	return answer.Value, nil
}

func interactive(environment remote.Environment) bool {
	return environment.Interactive && environment.Prompts != nil
}
