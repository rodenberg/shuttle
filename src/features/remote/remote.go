// Package remote defines the FileSystem every protocol adapter and the local
// disk implement, so the rest of the backend never knows which protocol it
// talks to. It asks for capabilities instead.
package remote

import (
	"context"
	"io"
	"net"
	"time"

	"shuttle/src/domain"
)

// FileSystem is one connection to a server, a bucket or the local disk. A
// FileSystem serves one operation at a time unless its documentation says
// otherwise; the sessions and the transfer pool open one per worker.
type FileSystem interface {
	Capabilities() domain.Capabilities
	// Info describes the connection for the tab and the status bar.
	Info() Info
	// List returns one page. Token is empty for the first page.
	List(ctx context.Context, path string, token string) (domain.Listing, error)
	// Stat describes one entry; a missing entry is a notFound failure.
	Stat(ctx context.Context, path string) (domain.Entry, error)
	// OpenRead starts reading at an offset, for downloads and resumes.
	OpenRead(ctx context.Context, path string, offset int64) (io.ReadCloser, error)
	// OpenWrite starts writing at an offset. Size is known up front, which
	// S3 needs. The writer replaces the file only once committed where the
	// file system is atomic (S3); elsewhere the transfer engine writes under
	// a temporary name and renames.
	OpenWrite(ctx context.Context, path string, offset int64, options WriteOptions) (Writer, error)
	MakeFolder(ctx context.Context, path string) error
	Rename(ctx context.Context, from string, to string) error
	// Remove deletes a file, or an empty folder. RemoveAll in this package
	// deletes a folder with its content.
	Remove(ctx context.Context, path string) error
	SetModifiedTime(ctx context.Context, path string, modified time.Time) error
	Close() error
}

// Info describes a live connection.
type Info struct {
	// Security is the short text of the tab chip: "ssh-ed25519 · verified",
	// "TLS 1.3", "Not encrypted".
	Security string
	// SecurityDetail is the longer text shown when the chip is clicked.
	SecurityDetail string
	Insecure       bool
	// HomePath is where a session without a start folder opens.
	HomePath string
	// TemporaryCredentials tells the credentials expire on their own (SSO,
	// a role, a session token).
	TemporaryCredentials bool
	// Banner is what the server said when the connection opened.
	Banner string
	// User is the name the server knows the user by.
	User string
}

// WriteOptions tell a writer what it writes.
type WriteOptions struct {
	Size       int64
	ModifiedAt time.Time
	// ContentType is guessed from the extension when empty (S3).
	ContentType string
	// ResumeState is what OnResumeState last reported for this transfer, to
	// continue an interrupted upload (S3 multipart).
	ResumeState string
	// OnResumeState is called with the new state whenever more of the file
	// is safely stored, such as after each S3 part.
	OnResumeState func(state string)
	// Multipart settings, for S3.
	MultipartThreshold int64
	PartSize           int64
	PartConcurrency    int
	// StorageClass, ServerSideEncryption, KMSKeyID and ACL override the
	// connection's upload settings when set (S3).
	StorageClass string
}

// Writer finishes with Commit, which returns what the server says it stored.
type Writer interface {
	io.Writer
	Commit(ctx context.Context) (Stored, error)
	// Abort drops what was written. With keep, what can be resumed stays
	// (an S3 multipart upload), otherwise it is removed.
	Abort(ctx context.Context, keep bool) error
}

// Stored is what a server reports after a write.
type Stored struct {
	Size int64
	// Verified is "checksum" when the server confirmed a checksum of the
	// content, empty otherwise.
	Verified string
	ETag     string
}

// Resumable is a writer that decides itself where a resume starts, such as
// an S3 multipart upload that keeps the parts already sent.
type Resumable interface {
	// ResumeOffset is where the source must be read from.
	ResumeOffset() int64
}

// Atomic is a file system whose writes replace a file only on commit, so
// the engine needs no temporary name.
type Atomic interface {
	AtomicWrites() bool
}

// PermissionSetter changes Unix permissions.
type PermissionSetter interface {
	SetPermissions(ctx context.Context, path string, mode uint32, recursive bool) error
}

// Copier copies on the server, without the data passing through here.
type Copier interface {
	Copy(ctx context.Context, from string, to string) error
}

// Hasher returns the checksum of a file computed by the server, as
// lowercase hexadecimal.
type Hasher interface {
	Hash(ctx context.Context, path string, algorithm string) (string, error)
}

// Sharer makes a presigned link to a file.
type Sharer interface {
	ShareLink(ctx context.Context, path string, expiry time.Duration) (domain.ShareLink, error)
}

// SpaceReporter reports the free space of the folder's disk.
type SpaceReporter interface {
	FreeSpace(ctx context.Context, path string) (int64, error)
}

// Pinger keeps a connection alive and tells when it dropped.
type Pinger interface {
	Ping(ctx context.Context) error
}

// ObjectStore is what only object storage (S3) offers.
type ObjectStore interface {
	ObjectDetails(ctx context.Context, path string) (domain.ObjectDetails, error)
	SetMetadata(ctx context.Context, path string, metadata domain.ObjectMetadata) error
	SetStorageClass(ctx context.Context, path string, storageClass string) error
	UnfinishedUploads(ctx context.Context, path string, olderThan time.Duration) ([]domain.UnfinishedUpload, error)
	AbortUploads(ctx context.Context, path string, uploads []domain.UnfinishedUpload) error
}

// Dialer opens a FileSystem for a connection, asking the user through
// prompts when it must.
type Dialer interface {
	Dial(ctx context.Context, connection domain.Connection, environment Environment) (FileSystem, error)
}

// DialerFunc adapts a function to the Dialer interface.
type DialerFunc func(ctx context.Context, connection domain.Connection, environment Environment) (FileSystem, error)

// Dial calls the function.
func (function DialerFunc) Dial(ctx context.Context, connection domain.Connection, environment Environment) (FileSystem, error) {
	return function(ctx, connection, environment)
}

// Environment is what a dialer needs besides the connection.
type Environment struct {
	// SessionID names the session the prompts belong to.
	SessionID string
	Secrets   SecretSource
	Prompts   Prompter
	Log       Logger
	// Certificates holds the TLS certificates the user trusted.
	Certificates CertificateTrust
	Timeout      time.Duration
	KeepAlive    time.Duration
	// HomeDirectory holds .ssh and .aws; the user's home when empty.
	HomeDirectory string
	// ResolveConnection finds a saved connection, for an SFTP jump host.
	ResolveConnection func(identifier string) (domain.Connection, bool)
	// SecretsFor reads the secrets of another saved connection, such as a
	// jump host; nil when not available.
	SecretsFor func(connectionID string) SecretSource
	// DialContext opens network connections through the proxy of the
	// settings; nil connects directly.
	DialContext func(ctx context.Context, network string, address string) (net.Conn, error)
	// Interactive is false for transfer pool connections: they never ask
	// the user what the browsing connection already asked, and fail
	// instead.
	Interactive bool
}

// SecretSource reads and keeps the secrets of a connection.
type SecretSource interface {
	// Secret returns the secret of the connection, such as
	// domain.SecretPassword.
	Secret(secret string) (string, bool)
	// Remember keeps a secret the user typed in a prompt, for this session
	// and, with persist, in the Keychain.
	Remember(secret string, value string, persist bool)
}

// Prompter asks the user a question and waits for the answer.
type Prompter interface {
	Ask(ctx context.Context, prompt domain.Prompt) (domain.PromptAnswer, error)
}

// Logger receives protocol lines. Secrets must be masked before.
type Logger interface {
	Log(direction string, text string)
}

// Log directions.
const (
	LogOut  = "out"
	LogIn   = "in"
	LogInfo = "info"
)

// CertificateTrust remembers the TLS certificates the user trusted.
type CertificateTrust interface {
	IsTrusted(host string, port int, fingerprintSHA256 string) bool
	Trust(certificate domain.TrustedCertificate) error
}

// MemorySecrets is a SecretSource holding values in memory, for quick
// connections and tests.
type MemorySecrets map[string]string

// Secret returns the value.
func (secrets MemorySecrets) Secret(secret string) (string, bool) {
	value, found := secrets[secret]
	return value, found
}

// Remember keeps the value.
func (secrets MemorySecrets) Remember(secret string, value string, _ bool) {
	secrets[secret] = value
}

// DiscardLogger drops every line.
type DiscardLogger struct{}

// Log does nothing.
func (DiscardLogger) Log(string, string) {}

// RefusingPrompter answers every prompt with cancel, for tests and
// non-interactive connections.
type RefusingPrompter struct{}

// Ask refuses.
func (RefusingPrompter) Ask(context.Context, domain.Prompt) (domain.PromptAnswer, error) {
	return domain.PromptAnswer{Choice: domain.ChoiceCancel}, nil
}

// DialNetwork opens a connection through the environment's proxy, or
// directly with the timeout.
func (environment Environment) DialNetwork(ctx context.Context, network string, address string, timeout time.Duration) (net.Conn, error) {
	if environment.DialContext != nil {
		if timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		return environment.DialContext(ctx, network, address)
	}
	dialer := net.Dialer{Timeout: timeout}
	return dialer.DialContext(ctx, network, address)
}
