package s3

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
)

const (
	certificateDateLayout  = "2006-01-02 15:04 MST"
	defaultHTTPSPort       = 443
	idleConnectionTimeout  = 90 * time.Second
	maximumIdleConnections = 32
)

// certificateError is a certificate that failed the system checks and that
// the user did not trust.
type certificateError struct {
	host        string
	port        int
	problem     string
	certificate *x509.Certificate
	fingerprint string
}

func (failure *certificateError) Error() string {
	return "untrusted certificate for " + failure.host + ": " + failure.problem
}

// certificateGuard checks server certificates against the system store,
// then against the certificates the user trusted, once or for good.
type certificateGuard struct {
	// host is the host of the endpoint, used when the handshake carries no
	// server name, as for an IP address.
	host         string
	port         int
	certificates remote.CertificateTrust

	mutex       sync.Mutex
	acceptedNow map[string]bool
	lastFailure *certificateError

	tlsVersion atomic.Uint32
}

func newCertificateGuard(host string, port int, certificates remote.CertificateTrust) *certificateGuard {
	return &certificateGuard{host: host, port: port, certificates: certificates, acceptedNow: map[string]bool{}}
}

// verify runs after the handshake, in place of the default verification,
// so a certificate the user trusted is accepted.
func (guard *certificateGuard) verify(state tls.ConnectionState) error {
	guard.tlsVersion.Store(uint32(state.Version))
	host := state.ServerName
	if host == "" {
		host = guard.host
	}
	if len(state.PeerCertificates) == 0 {
		return &certificateError{host: host, port: guard.port, problem: "the server sent no certificate"}
	}
	leaf := state.PeerCertificates[0]
	intermediates := x509.NewCertPool()
	for _, certificate := range state.PeerCertificates[1:] {
		intermediates.AddCert(certificate)
	}
	_, verifyError := leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: intermediates})
	if verifyError == nil {
		return nil
	}
	digest := sha256.Sum256(leaf.Raw)
	fingerprint := hex.EncodeToString(digest[:])

	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	if guard.acceptedNow[fingerprint] {
		return nil
	}
	if guard.certificates != nil && guard.certificates.IsTrusted(host, guard.port, fingerprint) {
		return nil
	}
	failure := &certificateError{host: host, port: guard.port, problem: describeCertificateProblem(verifyError), certificate: leaf, fingerprint: fingerprint}
	guard.lastFailure = failure
	return failure
}

// accept trusts a certificate for the life of this connection.
func (guard *certificateGuard) accept(fingerprint string) {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()
	guard.acceptedNow[fingerprint] = true
}

// version returns the TLS version text of the last handshake.
func (guard *certificateGuard) version() string {
	switch guard.tlsVersion.Load() {
	case tls.VersionTLS13:
		return "TLS 1.3"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case 0:
		return "TLS"
	}
	return "TLS (old)"
}

func describeCertificateProblem(err error) string {
	switch typed := err.(type) {
	case x509.UnknownAuthorityError:
		if typed.Cert != nil && typed.Cert.Subject.String() == typed.Cert.Issuer.String() {
			return "it is self-signed"
		}
		return "it is signed by an unknown authority"
	case x509.HostnameError:
		return "it was issued for another name"
	case x509.CertificateInvalidError:
		if typed.Reason == x509.Expired {
			return "it has expired or is not valid yet"
		}
		return "it is not valid"
	}
	return err.Error()
}

// certificatePrompt is the question shown for an untrusted certificate.
func certificatePrompt(sessionID string, failure *certificateError) domain.Prompt {
	details := map[string]string{
		"host":              failure.host,
		"port":              strconv.Itoa(failure.port),
		"fingerprintSha256": failure.fingerprint,
		"problem":           failure.problem,
	}
	if failure.certificate != nil {
		details["subject"] = failure.certificate.Subject.String()
		details["issuer"] = failure.certificate.Issuer.String()
		details["validFrom"] = failure.certificate.NotBefore.Format(certificateDateLayout)
		details["validUntil"] = failure.certificate.NotAfter.Format(certificateDateLayout)
	}
	return domain.Prompt{
		Kind:      domain.PromptCertificate,
		SessionID: sessionID,
		Title:     "The certificate of " + failure.host + " is not trusted",
		Message:   "The certificate failed the checks of this computer because " + failure.problem + ". Connect only if you expect this certificate, for example on your own MinIO server.",
		Details:   details,
		Choices:   []string{domain.ChoiceCancel, domain.ChoiceConnectOnce, domain.ChoiceTrust},
	}
}

// newHTTPClient returns a client whose TLS checks go through the guard. The
// timeout bounds connecting and the wait for response headers, not the
// body, so large transfers are not cut.
func newHTTPClient(guard *certificateGuard, timeout time.Duration, environment remote.Environment) *http.Client {
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: timeout}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          maximumIdleConnections,
		MaxIdleConnsPerHost:   maximumIdleConnections,
		IdleConnTimeout:       idleConnectionTimeout,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			// The guard verifies instead, so trusted certificates pass.
			InsecureSkipVerify: true,
			VerifyConnection:   guard.verify,
		},
	}
	if environment.DialContext != nil {
		// The proxy of the settings tunnels every connection itself.
		transport.Proxy = nil
		transport.DialContext = environment.DialContext
	}
	return &http.Client{Transport: transport}
}

// trustedCertificate is what is saved when the user trusts a certificate.
func trustedCertificate(failure *certificateError) domain.TrustedCertificate {
	certificate := domain.TrustedCertificate{
		ID:                domain.NewIdentifier(),
		Host:              failure.host,
		Port:              failure.port,
		FingerprintSHA256: failure.fingerprint,
		TrustedAt:         time.Now(),
	}
	if failure.certificate != nil {
		certificate.Subject = failure.certificate.Subject.String()
		certificate.ExpiresAt = failure.certificate.NotAfter
	}
	return certificate
}

func asCertificateError(err error) *certificateError {
	var certificate *certificateError
	if errors.As(err, &certificate) {
		return certificate
	}
	return nil
}
