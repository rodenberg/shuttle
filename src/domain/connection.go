package domain

import (
	"strconv"
	"strings"
	"time"
)

// Protocol names how a connection talks to its server.
type Protocol string

// Protocols.
const (
	ProtocolSFTP Protocol = "sftp"
	ProtocolFTP  Protocol = "ftp"
	ProtocolS3   Protocol = "s3"
)

// Default ports of the protocols.
const (
	DefaultSFTPPort        = 22
	DefaultFTPPort         = 21
	DefaultImplicitFTPPort = 990
)

// Authentication methods.
const (
	AuthenticationPassword    = "password"
	AuthenticationKeyFile     = "keyFile"
	AuthenticationAgent       = "agent"
	AuthenticationAnonymous   = "anonymous"
	AuthenticationAccessKey   = "accessKey"
	AuthenticationProfile     = "profile"
	AuthenticationEnvironment = "environment"
)

// FTP encryption modes.
const (
	FTPEncryptionExplicit = "explicit"
	FTPEncryptionImplicit = "implicit"
	FTPEncryptionNone     = "none"
)

// S3 addressing styles.
const (
	AddressingAuto    = "auto"
	AddressingPath    = "path"
	AddressingVirtual = "virtual"
)

// ColorLabels are the names a connection color can take, empty for none.
var ColorLabels = []string{"red", "orange", "yellow", "green", "blue", "purple", "grey"}

// Connection is a saved server or bucket. Its secret is in the secret store.
type Connection struct {
	ID              string   `json:"id"`
	FolderID        string   `json:"folderId"`
	Name            string   `json:"name"`
	Protocol        Protocol `json:"protocol"`
	Host            string   `json:"host"`
	Port            int      `json:"port"`
	User            string   `json:"user"`
	Authentication  string   `json:"authentication"`
	RemoteStartPath string   `json:"remoteStartPath"`
	LocalStartPath  string   `json:"localStartPath"`
	Color           string   `json:"color"`
	Notes           string   `json:"notes"`
	// Starred puts the connection at the top of the bookmarks.
	Starred bool         `json:"starred"`
	SFTP    *SFTPOptions `json:"sftp,omitempty"`
	FTP     *FTPOptions  `json:"ftp,omitempty"`
	S3      *S3Options   `json:"s3,omitempty"`
	// MaximumTransfers limits transfers at once for this connection; 0 uses
	// the global setting.
	MaximumTransfers int `json:"maximumTransfers"`
	// HasSecret tells the editor a secret is stored, without sending it.
	HasSecret       bool      `json:"hasSecret"`
	Position        int       `json:"position"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	LastConnectedAt time.Time `json:"lastConnectedAt"`
}

// SFTPOptions are the settings only SFTP connections have.
type SFTPOptions struct {
	IdentityFile        string `json:"identityFile"`
	UseSSHConfiguration bool   `json:"useSshConfiguration"`
	JumpConnectionID    string `json:"jumpConnectionId"`
	KeepAliveSeconds    int    `json:"keepAliveSeconds"`
	// UploadUnderTemporaryName overrides the global setting when set.
	UploadUnderTemporaryName *bool `json:"uploadUnderTemporaryName"`
}

// FTPOptions are the settings only FTP connections have.
type FTPOptions struct {
	Encryption               string `json:"encryption"`
	Passive                  bool   `json:"passive"`
	Encoding                 string `json:"encoding"`
	TrustSystemCertificates  bool   `json:"trustSystemCertificates"`
	UploadUnderTemporaryName *bool  `json:"uploadUnderTemporaryName"`
}

// S3Options are the settings only S3 connections have.
type S3Options struct {
	Provider             string `json:"provider"`
	Region               string `json:"region"`
	Endpoint             string `json:"endpoint"`
	Bucket               string `json:"bucket"`
	Profile              string `json:"profile"`
	AccessKeyID          string `json:"accessKeyId"`
	Addressing           string `json:"addressing"`
	StorageClass         string `json:"storageClass"`
	ServerSideEncryption string `json:"serverSideEncryption"`
	KMSKeyID             string `json:"kmsKeyId"`
	ACL                  string `json:"acl"`
	// AccountID fills the endpoint of providers such as Cloudflare R2.
	AccountID string `json:"accountId"`
}

// EffectivePort returns the port, or the default of the protocol.
func (connection Connection) EffectivePort() int {
	if connection.Port > 0 {
		return connection.Port
	}
	switch connection.Protocol {
	case ProtocolSFTP:
		return DefaultSFTPPort
	case ProtocolFTP:
		if connection.FTP != nil && connection.FTP.Encryption == FTPEncryptionImplicit {
			return DefaultImplicitFTPPort
		}
		return DefaultFTPPort
	}
	return 0
}

// WithDefaults fills the options of the protocol with their defaults, so a
// connection read from an older export or a quick connection is complete.
func (connection Connection) WithDefaults() Connection {
	switch connection.Protocol {
	case ProtocolSFTP:
		if connection.SFTP == nil {
			connection.SFTP = &SFTPOptions{UseSSHConfiguration: true}
		}
		if connection.Authentication == "" {
			connection.Authentication = AuthenticationAgent
		}
	case ProtocolFTP:
		if connection.FTP == nil {
			connection.FTP = &FTPOptions{Encryption: FTPEncryptionExplicit, Passive: true, Encoding: "utf-8", TrustSystemCertificates: true}
		}
		if connection.FTP.Encryption == "" {
			connection.FTP.Encryption = FTPEncryptionExplicit
		}
		if connection.FTP.Encoding == "" {
			connection.FTP.Encoding = "utf-8"
		}
		if connection.Authentication == "" {
			connection.Authentication = AuthenticationPassword
		}
	case ProtocolS3:
		if connection.S3 == nil {
			connection.S3 = &S3Options{Provider: ProviderAWS, Addressing: AddressingAuto}
		}
		if connection.S3.Provider == "" {
			connection.S3.Provider = ProviderAWS
		}
		if connection.S3.Addressing == "" {
			connection.S3.Addressing = AddressingAuto
		}
		if connection.Authentication == "" {
			connection.Authentication = AuthenticationAccessKey
		}
	}
	return connection
}

// Address writes the connection as protocol://user@host:port, without any
// secret, for history and display.
func (connection Connection) Address() string {
	switch connection.Protocol {
	case ProtocolS3:
		if connection.S3 == nil {
			return "s3://"
		}
		// The access key ID is no secret; it lets a quick tab ask for only
		// the secret access key when it comes back.
		user := ""
		if connection.Authentication == AuthenticationAccessKey && connection.S3.AccessKeyID != "" {
			user = connection.S3.AccessKeyID + "@"
		}
		// R2 names its account in the address, so a quick tab reopens on
		// the same account: r2://KEY@ACCOUNT/bucket.
		if connection.S3.Provider == ProviderR2 {
			address := "r2://" + user + connection.S3.R2ShortHost()
			if connection.S3.Bucket != "" {
				address += "/" + connection.S3.Bucket
			}
			return address
		}
		return "s3://" + user + connection.S3.Bucket
	default:
		scheme := string(connection.Protocol)
		if connection.Protocol == ProtocolFTP && connection.FTP != nil && connection.FTP.Encryption != FTPEncryptionNone {
			scheme = "ftps"
		}
		var builder strings.Builder
		builder.WriteString(scheme + "://")
		if connection.User != "" {
			builder.WriteString(connection.User + "@")
		}
		builder.WriteString(connection.Host)
		if connection.Port > 0 {
			builder.WriteString(":" + strconv.Itoa(connection.Port))
		}
		return builder.String()
	}
}

// Validate reports the first problem of a connection about to be saved.
func (connection Connection) Validate() error {
	if strings.TrimSpace(connection.Name) == "" {
		return errEmptyField("the name")
	}
	switch connection.Protocol {
	case ProtocolSFTP, ProtocolFTP:
		if strings.TrimSpace(connection.Host) == "" {
			return errEmptyField("the host")
		}
	case ProtocolS3:
		if connection.S3 == nil {
			return errInvalidField("S3 options are missing")
		}
		preset, found := ProviderPreset(connection.S3.Provider)
		if !found {
			return errInvalidField("unknown provider " + connection.S3.Provider)
		}
		if preset.EndpointTyped && strings.TrimSpace(connection.S3.Endpoint) == "" {
			return errEmptyField("the endpoint")
		}
		if preset.NeedsAccountID && strings.TrimSpace(connection.S3.AccountID) == "" && strings.TrimSpace(connection.S3.Endpoint) == "" {
			return errEmptyField("the account ID")
		}
		if connection.Authentication == AuthenticationAccessKey && strings.TrimSpace(connection.S3.AccessKeyID) == "" {
			return errEmptyField("the access key ID")
		}
	default:
		return errInvalidField("unknown protocol " + string(connection.Protocol))
	}
	if connection.Port < 0 || connection.Port > 65535 {
		return errInvalidField("the port must be between 1 and 65535")
	}
	if connection.Color != "" && !containsText(ColorLabels, connection.Color) {
		return errInvalidField("unknown color " + connection.Color)
	}
	if connection.MaximumTransfers < 0 || connection.MaximumTransfers > 10 {
		return errInvalidField("transfers at once must be between 0 and 10")
	}
	return nil
}

// Folder is a named group of connections in the sidebar.
type Folder struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Position  int       `json:"position"`
	Collapsed bool      `json:"collapsed"`
	CreatedAt time.Time `json:"createdAt"`
}

// Secret names of a connection in the secret store.
const (
	SecretPassword        = "password"
	SecretPassphrase      = "passphrase"
	SecretSecretAccessKey = "secretAccessKey"
	SecretSessionToken    = "sessionToken"
)

// SecretName is the name a secret of a connection is stored under.
func SecretName(connectionID string, secret string) string {
	return "connection." + connectionID + "." + secret
}

func containsText(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
