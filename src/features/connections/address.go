package connections

import (
	"net/url"
	"strconv"
	"strings"

	"shuttle/src/domain"
)

// QuickTarget is what the quick connect bar understood of an address.
type QuickTarget struct {
	Protocol domain.Protocol `json:"protocol"`
	Host     string          `json:"host"`
	Port     int             `json:"port"`
	User     string          `json:"user"`
	Path     string          `json:"path"`
	// Bucket is set for s3:// addresses.
	Bucket string `json:"bucket"`
	// Encryption is set for ftp:// (none) and ftps:// (implicit) addresses.
	Encryption string `json:"encryption"`
	// Recognized tells whether the protocol came from the text, so the bar
	// may switch its protocol menu.
	Recognized bool `json:"recognized"`
}

// ParseAddress reads user@host, host:port, sftp://user@host:2222/path,
// ftp://..., ftps://..., s3://bucket/prefix or an ssh configuration alias.
// The fallback protocol applies when the text names none.
func ParseAddress(text string, fallback domain.Protocol) QuickTarget {
	text = strings.TrimSpace(text)
	target := QuickTarget{Protocol: fallback}
	if text == "" {
		return target
	}
	if scheme, rest, found := strings.Cut(text, "://"); found {
		return parseURL(strings.ToLower(scheme), rest, fallback)
	}
	if fallback == domain.ProtocolS3 {
		// With S3 chosen, bare text is bucket/prefix.
		target = parseURL("s3", text, fallback)
		target.Recognized = false
		return target
	}
	if user, rest, found := strings.Cut(text, "@"); found && !strings.Contains(user, "/") {
		target.User = user
		text = rest
	}
	if host, path, found := strings.Cut(text, "/"); found {
		text = host
		target.Path = "/" + path
	}
	target.Host, target.Port = splitHostPort(text)
	return target
}

func parseURL(scheme string, rest string, fallback domain.Protocol) QuickTarget {
	target := QuickTarget{Protocol: fallback, Recognized: true}
	switch scheme {
	case "sftp", "ssh", "scp":
		target.Protocol = domain.ProtocolSFTP
	case "ftp":
		target.Protocol = domain.ProtocolFTP
		target.Encryption = domain.FTPEncryptionExplicit
	case "ftps":
		target.Protocol = domain.ProtocolFTP
		target.Encryption = domain.FTPEncryptionImplicit
	case "ftpes":
		target.Protocol = domain.ProtocolFTP
		target.Encryption = domain.FTPEncryptionExplicit
	case "s3":
		target.Protocol = domain.ProtocolS3
		bucket, prefix, _ := strings.Cut(rest, "/")
		// s3://ACCESSKEYID@bucket names the access key to sign in with.
		if user, name, found := strings.Cut(bucket, "@"); found {
			target.User, bucket = user, name
		}
		target.Bucket = bucket
		if prefix != "" {
			target.Path = "/" + strings.TrimSuffix(prefix, "/")
		}
		return target
	default:
		target.Recognized = false
	}
	parsed, err := url.Parse(scheme + "://" + rest)
	if err != nil {
		return target
	}
	if parsed.User != nil {
		target.User = parsed.User.Username()
	}
	target.Host = parsed.Hostname()
	if port, err := strconv.Atoi(parsed.Port()); err == nil {
		target.Port = port
	}
	if parsed.Path != "" && parsed.Path != "/" {
		target.Path = parsed.Path
	}
	return target
}

// splitHostPort separates host:port, keeping IPv6 addresses whole.
func splitHostPort(text string) (string, int) {
	if strings.HasPrefix(text, "[") {
		if end := strings.Index(text, "]"); end > 0 {
			host := text[1:end]
			if port, err := strconv.Atoi(strings.TrimPrefix(text[end+1:], ":")); err == nil {
				return host, port
			}
			return host, 0
		}
	}
	if strings.Count(text, ":") == 1 {
		host, portText, _ := strings.Cut(text, ":")
		if port, err := strconv.Atoi(portText); err == nil {
			return host, port
		}
	}
	return text, 0
}

// QuickConnection turns a quick target into an unsaved connection.
func QuickConnection(target QuickTarget) domain.Connection {
	connection := domain.Connection{
		ID:              domain.NewIdentifier(),
		Protocol:        target.Protocol,
		Host:            target.Host,
		Port:            target.Port,
		User:            target.User,
		RemoteStartPath: target.Path,
	}
	switch target.Protocol {
	case domain.ProtocolSFTP:
		connection.Authentication = domain.AuthenticationAgent
	case domain.ProtocolFTP:
		connection.Authentication = domain.AuthenticationPassword
		if target.User == "" || strings.EqualFold(target.User, "anonymous") {
			connection.Authentication = domain.AuthenticationAnonymous
		}
		connection.FTP = &domain.FTPOptions{Encryption: target.Encryption, Passive: true, Encoding: "utf-8", TrustSystemCertificates: true}
	case domain.ProtocolS3:
		connection.User = ""
		connection.Authentication = domain.AuthenticationEnvironment
		connection.S3 = &domain.S3Options{Provider: domain.ProviderAWS, Bucket: target.Bucket, Addressing: domain.AddressingAuto}
		if target.User != "" {
			connection.Authentication = domain.AuthenticationAccessKey
			connection.S3.AccessKeyID = target.User
		}
	}
	connection = connection.WithDefaults()
	connection.Name = quickName(connection)
	return connection
}

func quickName(connection domain.Connection) string {
	if connection.Protocol == domain.ProtocolS3 {
		if connection.S3.Bucket != "" {
			return connection.S3.Bucket
		}
		if connection.S3.AccessKeyID != "" {
			return "Buckets of " + connection.S3.AccessKeyID
		}
		return "All buckets"
	}
	if connection.User != "" {
		return connection.User + "@" + connection.Host
	}
	return connection.Host
}
