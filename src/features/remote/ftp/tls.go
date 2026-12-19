package ftp

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"shuttle/src/features/remote"
)

const (
	minimumTLSVersion = tls.VersionTLS12
	// sessionCacheSize holds the TLS sessions of the control connection,
	// which data connections resume (ProFTPD and vsftpd require it).
	sessionCacheSize = 8
)

// errCertificateNeedsDecision stops a handshake whose certificate the
// system does not trust and the user has not trusted yet. The dialer then
// asks the user outside the handshake, so no server times out waiting.
var errCertificateNeedsDecision = errors.New("the certificate needs the user's decision")

// certificateProblem describes a certificate the system refused.
type certificateProblem struct {
	Subject     string
	Issuer      string
	ValidFrom   time.Time
	ValidUntil  time.Time
	Fingerprint string
	Problem     string
}

// certificateVerifier checks the certificates of the control and data
// connections. It accepts what the system trusts, what the user trusted
// earlier and what the user accepted for this connection.
type certificateVerifier struct {
	host         string
	port         int
	systemTrust  bool
	trust        remote.CertificateTrust
	mutex        sync.Mutex
	accepted     string
	pending      *certificateProblem
	state        *tls.ConnectionState
	verification func(certificates []*x509.Certificate, host string) error
}

func newCertificateVerifier(host string, port int, systemTrust bool, trust remote.CertificateTrust) *certificateVerifier {
	return &certificateVerifier{host: host, port: port, systemTrust: systemTrust, trust: trust, verification: verifyWithSystem}
}

// tlsConfiguration returns the configuration shared by the control
// connection and every data connection, with one session cache so data
// connections resume the control connection's TLS session.
func (verifier *certificateVerifier) tlsConfiguration() *tls.Config {
	return &tls.Config{
		MinVersion:         minimumTLSVersion,
		ServerName:         verifier.host,
		ClientSessionCache: tls.NewLRUClientSessionCache(sessionCacheSize),
		// The checks happen in VerifyConnection, which also sees resumed
		// sessions, so that untrusted certificates can be offered to the
		// user instead of failing.
		InsecureSkipVerify: true,
		VerifyConnection:   verifier.verify,
	}
}

// accept marks a certificate as accepted for this connection.
func (verifier *certificateVerifier) accept(fingerprint string) {
	verifier.mutex.Lock()
	defer verifier.mutex.Unlock()
	verifier.accepted = fingerprint
	verifier.pending = nil
}

// takePending returns the certificate that stopped the last handshake.
func (verifier *certificateVerifier) takePending() *certificateProblem {
	verifier.mutex.Lock()
	defer verifier.mutex.Unlock()
	pending := verifier.pending
	verifier.pending = nil
	return pending
}

// connectionState returns the state of the first verified connection.
func (verifier *certificateVerifier) connectionState() *tls.ConnectionState {
	verifier.mutex.Lock()
	defer verifier.mutex.Unlock()
	return verifier.state
}

func (verifier *certificateVerifier) verify(state tls.ConnectionState) error {
	if len(state.PeerCertificates) == 0 {
		return errors.New("the server sent no certificate")
	}
	leaf := state.PeerCertificates[0]
	fingerprint := Fingerprint(leaf)
	verifier.mutex.Lock()
	accepted := verifier.accepted == fingerprint
	verifier.mutex.Unlock()

	if !accepted {
		var problem error
		if verifier.systemTrust {
			problem = verifier.verification(state.PeerCertificates, verifier.host)
		} else {
			problem = errors.New("the system certificates are not trusted for this connection")
		}
		if problem != nil && !(verifier.trust != nil && verifier.trust.IsTrusted(verifier.host, verifier.port, fingerprint)) {
			verifier.mutex.Lock()
			verifier.pending = &certificateProblem{
				Subject:     leaf.Subject.String(),
				Issuer:      leaf.Issuer.String(),
				ValidFrom:   leaf.NotBefore,
				ValidUntil:  leaf.NotAfter,
				Fingerprint: fingerprint,
				Problem:     problem.Error(),
			}
			verifier.mutex.Unlock()
			return errCertificateNeedsDecision
		}
	}

	verifier.mutex.Lock()
	if verifier.state == nil {
		recorded := state
		verifier.state = &recorded
	}
	verifier.mutex.Unlock()
	return nil
}

// verifyWithSystem checks the chain against the system store and the host
// name.
func verifyWithSystem(certificates []*x509.Certificate, host string) error {
	intermediates := x509.NewCertPool()
	for _, certificate := range certificates[1:] {
		intermediates.AddCert(certificate)
	}
	_, err := certificates[0].Verify(x509.VerifyOptions{DNSName: host, Intermediates: intermediates})
	return describeCertificateError(err)
}

func describeCertificateError(err error) error {
	if err == nil {
		return nil
	}
	var unknownAuthority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	switch {
	case errors.As(err, &unknownAuthority):
		return errors.New("the certificate is not signed by an authority this computer trusts (self-signed?)")
	case errors.As(err, &hostname):
		return fmt.Errorf("the certificate is not valid for this host name: %w", err)
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return errors.New("the certificate has expired or is not valid yet")
	}
	return err
}

// Fingerprint returns the SHA-256 fingerprint of a certificate as lowercase
// hexadecimal.
func Fingerprint(certificate *x509.Certificate) string {
	sum := sha256.Sum256(certificate.Raw)
	return hex.EncodeToString(sum[:])
}

// tlsVersionName names a TLS version the way the tab chip shows it.
func tlsVersionName(version uint16) string {
	switch version {
	case tls.VersionTLS13:
		return "TLS 1.3"
	case tls.VersionTLS12:
		return "TLS 1.2"
	}
	return "TLS"
}
