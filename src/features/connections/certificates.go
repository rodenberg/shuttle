package connections

import (
	"database/sql"
	"fmt"
	"strings"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
)

// Certificates remembers the TLS certificates the user chose to trust, per
// host and port. It implements remote.CertificateTrust.
type Certificates struct {
	database *sql.DB
}

// NewCertificates returns the store of trusted certificates.
func NewCertificates(connection *sql.DB) *Certificates {
	return &Certificates{database: connection}
}

// IsTrusted tells whether the user trusted this certificate for the host.
func (certificates *Certificates) IsTrusted(host string, port int, fingerprintSHA256 string) bool {
	var count int
	err := certificates.database.QueryRow(`SELECT COUNT(*) FROM trusted_certificates WHERE host = ? AND port = ? AND fingerprint_sha256 = ?`,
		strings.ToLower(host), port, strings.ToLower(fingerprintSHA256)).Scan(&count)
	return err == nil && count > 0
}

// Trust remembers a certificate.
func (certificates *Certificates) Trust(certificate domain.TrustedCertificate) error {
	if certificate.ID == "" {
		certificate.ID = domain.NewIdentifier()
	}
	_, err := certificates.database.Exec(`INSERT INTO trusted_certificates (id, host, port, fingerprint_sha256, subject, expires_at, trusted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (host, port, fingerprint_sha256) DO NOTHING`,
		certificate.ID, strings.ToLower(certificate.Host), certificate.Port, strings.ToLower(certificate.FingerprintSHA256),
		certificate.Subject, database.FormatTime(certificate.ExpiresAt), database.FormatTime(certificate.TrustedAt))
	if err != nil {
		return fmt.Errorf("trusting the certificate of %s: %w", certificate.Host, err)
	}
	return nil
}

// List returns the trusted certificates.
func (certificates *Certificates) List() ([]domain.TrustedCertificate, error) {
	rows, err := certificates.database.Query(`SELECT id, host, port, fingerprint_sha256, subject, expires_at, trusted_at FROM trusted_certificates ORDER BY host, port`)
	if err != nil {
		return nil, fmt.Errorf("listing trusted certificates: %w", err)
	}
	defer rows.Close()
	list := []domain.TrustedCertificate{}
	for rows.Next() {
		var certificate domain.TrustedCertificate
		var expiresAt, trustedAt string
		if err := rows.Scan(&certificate.ID, &certificate.Host, &certificate.Port, &certificate.FingerprintSHA256, &certificate.Subject, &expiresAt, &trustedAt); err != nil {
			return nil, fmt.Errorf("reading a trusted certificate: %w", err)
		}
		certificate.ExpiresAt = database.ParseTime(expiresAt)
		certificate.TrustedAt = database.ParseTime(trustedAt)
		list = append(list, certificate)
	}
	return list, rows.Err()
}

// Remove forgets a certificate.
func (certificates *Certificates) Remove(identifier string) error {
	if _, err := certificates.database.Exec(`DELETE FROM trusted_certificates WHERE id = ?`, identifier); err != nil {
		return fmt.Errorf("removing a trusted certificate: %w", err)
	}
	return nil
}
