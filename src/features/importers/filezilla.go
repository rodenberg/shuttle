package importers

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"shuttle/src/domain"
)

// fileZillaFolder holds the FileZilla sites outside any FileZilla folder.
const fileZillaFolder = "FileZilla"

// fileZillaFolderSeparator joins nested FileZilla folders, since shuttle
// folders are one level deep.
const fileZillaFolderSeparator = " / "

// FileZilla protocol numbers (ServerProtocol in FileZilla's server.h).
const (
	fileZillaFTP         = 0
	fileZillaSFTP        = 1
	fileZillaFTPS        = 3
	fileZillaFTPES       = 4
	fileZillaInsecureFTP = 6
	fileZillaS3          = 7
)

// FileZilla logon types (LogonType in FileZilla's server.h).
const (
	fileZillaAnonymous   = 0
	fileZillaNormal      = 1
	fileZillaAsk         = 2
	fileZillaInteractive = 3
	fileZillaAccount     = 4
	fileZillaKey         = 5
	fileZillaProfile     = 6
)

// Password encodings of sitemanager.xml.
const (
	fileZillaBase64 = "base64"
	fileZillaCrypt  = "crypt"
)

type fileZillaDocument struct {
	Servers fileZillaFolderElement `xml:"Servers"`
}

type fileZillaFolderElement struct {
	Text    string                   `xml:",chardata"`
	Folders []fileZillaFolderElement `xml:"Folder"`
	Servers []fileZillaServer        `xml:"Server"`
}

type fileZillaServer struct {
	Text      string            `xml:",chardata"`
	Host      string            `xml:"Host"`
	Port      string            `xml:"Port"`
	Protocol  string            `xml:"Protocol"`
	User      string            `xml:"User"`
	Pass      fileZillaPassword `xml:"Pass"`
	Logontype string            `xml:"Logontype"`
	Keyfile   string            `xml:"Keyfile"`
	Name      string            `xml:"Name"`
	RemoteDir string            `xml:"RemoteDir"`
	LocalDir  string            `xml:"LocalDir"`
	Comments  string            `xml:"Comments"`
}

type fileZillaPassword struct {
	Encoding string `xml:"encoding,attr"`
	Value    string `xml:",chardata"`
}

// fileZillaLocations are where FileZilla keeps its sites.
func fileZillaLocations(home string) []string {
	return []string{
		filepath.Join(home, ".config", "filezilla", "sitemanager.xml"),
		filepath.Join(home, "Library", "Application Support", "FileZilla", "sitemanager.xml"),
	}
}

// readFileZillaInstalled reads the first site manager file that exists.
func readFileZillaInstalled(home string) ([]found, string, error) {
	for _, location := range fileZillaLocations(home) {
		content, err := os.ReadFile(location)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, location, fmt.Errorf("reading %s: %w", location, err)
		}
		entries, err := parseFileZilla(content)
		return entries, location, err
	}
	return nil, "", nil
}

// parseFileZilla reads the sites of a sitemanager.xml.
func parseFileZilla(content []byte) ([]found, error) {
	var document fileZillaDocument
	if err := xml.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("reading the FileZilla sites: %w", err)
	}
	entries := []found{}
	collectFileZilla(document.Servers, nil, &entries)
	return entries, nil
}

func collectFileZilla(folder fileZillaFolderElement, path []string, entries *[]found) {
	folderName := fileZillaFolder
	if len(path) > 0 {
		folderName = strings.Join(path, fileZillaFolderSeparator)
	}
	for _, server := range folder.Servers {
		if entry, ok := fileZillaEntry(server); ok {
			entry.folder = folderName
			*entries = append(*entries, entry)
		}
	}
	for _, child := range folder.Folders {
		collectFileZilla(child, append(append([]string{}, path...), strings.TrimSpace(child.Text)), entries)
	}
}

// fileZillaEntry maps one site; sites of protocols shuttle does not speak
// are kept with a note so the user sees why they are not imported.
func fileZillaEntry(server fileZillaServer) (found, bool) {
	name := strings.TrimSpace(server.Name)
	if name == "" {
		name = strings.TrimSpace(server.Text)
	}
	if name == "" {
		name = strings.TrimSpace(server.Host)
	}
	protocol, _ := strconv.Atoi(strings.TrimSpace(server.Protocol))
	logon, _ := strconv.Atoi(strings.TrimSpace(server.Logontype))
	port, _ := strconv.Atoi(strings.TrimSpace(server.Port))
	connection := domain.Connection{
		Name:            name,
		Host:            strings.TrimSpace(server.Host),
		Port:            port,
		User:            server.User,
		Notes:           server.Comments,
		RemoteStartPath: decodeFileZillaPath(server.RemoteDir),
		LocalStartPath:  server.LocalDir,
	}
	entry := found{secrets: map[string]string{}}
	password, passwordKnown, protected := fileZillaPasswordOf(server.Pass)

	switch protocol {
	case fileZillaSFTP:
		connection.Protocol = domain.ProtocolSFTP
		connection.SFTP = &domain.SFTPOptions{UseSSHConfiguration: true}
		switch logon {
		case fileZillaKey:
			connection.Authentication = domain.AuthenticationKeyFile
			connection.SFTP.IdentityFile = strings.TrimSpace(server.Keyfile)
		case fileZillaNormal, fileZillaAsk, fileZillaInteractive, fileZillaAccount:
			connection.Authentication = domain.AuthenticationPassword
		default:
			connection.Authentication = domain.AuthenticationAgent
		}
	case fileZillaFTP, fileZillaFTPES, fileZillaFTPS, fileZillaInsecureFTP:
		connection.Protocol = domain.ProtocolFTP
		encryption := domain.FTPEncryptionExplicit
		if protocol == fileZillaFTPS {
			encryption = domain.FTPEncryptionImplicit
		} else if protocol == fileZillaInsecureFTP {
			encryption = domain.FTPEncryptionNone
		}
		connection.FTP = &domain.FTPOptions{Encryption: encryption, Passive: true, Encoding: "utf-8", TrustSystemCertificates: true}
		connection.Authentication = domain.AuthenticationPassword
		if logon == fileZillaAnonymous {
			connection.Authentication = domain.AuthenticationAnonymous
			connection.User = ""
		}
	case fileZillaS3:
		connection.Protocol = domain.ProtocolS3
		connection.S3 = &domain.S3Options{Provider: domain.ProviderAWS, Addressing: domain.AddressingAuto, AccessKeyID: server.User}
		if host := strings.ToLower(connection.Host); host != "" && !strings.HasSuffix(host, "amazonaws.com") {
			connection.S3.Provider = domain.ProviderOther
			connection.S3.Endpoint = "https://" + connection.Host
			applyR2(connection.S3, connection.Host)
		}
		connection.Authentication = domain.AuthenticationAccessKey
		if logon == fileZillaProfile {
			connection.Authentication = domain.AuthenticationProfile
		}
		connection.Host, connection.Port, connection.User = "", 0, ""
		if passwordKnown {
			entry.secrets[domain.SecretSecretAccessKey] = password
		}
	default:
		entry.connection = connection
		entry.note = "FileZilla protocol " + strconv.Itoa(protocol) + " is not supported"
		return entry, false
	}

	if connection.Protocol != domain.ProtocolS3 && connection.Authentication == domain.AuthenticationPassword && passwordKnown {
		entry.secrets[domain.SecretPassword] = password
	}
	if protected {
		entry.note = "Protected by a FileZilla master password, imported without its password"
	}
	if len(entry.secrets) == 0 {
		entry.secrets = nil
	}
	entry.connection = connection.WithDefaults()
	return entry, true
}

// fileZillaPasswordOf decodes a password: base64, plain text in old files,
// or protected by a master password.
func fileZillaPasswordOf(password fileZillaPassword) (value string, known bool, protected bool) {
	switch password.Encoding {
	case fileZillaCrypt:
		return "", false, true
	case fileZillaBase64:
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(password.Value))
		if err != nil || len(decoded) == 0 {
			return "", false, false
		}
		return string(decoded), true, false
	case "":
		if password.Value == "" {
			return "", false, false
		}
		return password.Value, true, false
	}
	return "", false, false
}

// decodeFileZillaPath reads FileZilla's safe path form, such as
// "1 0 3 var 3 www" for /var/www: a server type, a prefix length and
// prefix, then each segment as its length and text.
func decodeFileZillaPath(encoded string) string {
	reader := bytes.NewBufferString(strings.TrimSpace(encoded))
	if reader.Len() == 0 {
		return ""
	}
	if _, ok := readFileZillaNumber(reader); !ok {
		return ""
	}
	prefixLength, ok := readFileZillaNumber(reader)
	if !ok {
		return ""
	}
	if prefixLength > 0 {
		if _, ok := readFileZillaText(reader, prefixLength); !ok {
			return ""
		}
	}
	segments := []string{}
	for reader.Len() > 0 {
		length, ok := readFileZillaNumber(reader)
		if !ok {
			return ""
		}
		segment, ok := readFileZillaText(reader, length)
		if !ok {
			return ""
		}
		segments = append(segments, segment)
	}
	return "/" + strings.Join(segments, "/")
}

func readFileZillaNumber(reader *bytes.Buffer) (int, bool) {
	text, err := reader.ReadString(' ')
	text = strings.TrimSpace(text)
	if text == "" && err != nil {
		return 0, false
	}
	number, conversionError := strconv.Atoi(text)
	return number, conversionError == nil && number >= 0
}

// readFileZillaText reads a segment of length characters and the space
// after it.
func readFileZillaText(reader *bytes.Buffer, length int) (string, bool) {
	var builder strings.Builder
	for count := 0; count < length; count++ {
		character, size, err := reader.ReadRune()
		if err != nil || (character == utf8.RuneError && size == 1) {
			return "", false
		}
		builder.WriteRune(character)
	}
	if next, _, err := reader.ReadRune(); err == nil && next != ' ' {
		_ = reader.UnreadRune()
	}
	return builder.String(), true
}
