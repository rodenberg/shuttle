package importers

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"shuttle/src/domain"
)

// cyberduckFolder holds the connections imported from Cyberduck.
const cyberduckFolder = "Cyberduck"

// cyberduckExtension marks a Cyberduck bookmark file.
const cyberduckExtension = ".duck"

// cyberduckDirectories are where Cyberduck keeps its bookmarks, the App
// Store and the direct download versions.
func cyberduckDirectories(home string) []string {
	return []string{
		filepath.Join(home, "Library", "Group Containers", "G69SCX94XU.duck", "Library", "Application Support", "duck", "Bookmarks"),
		filepath.Join(home, "Library", "Application Support", "Cyberduck", "Bookmarks"),
	}
}

// readCyberduckInstalled reads every bookmark of the first folder that has
// some.
func readCyberduckInstalled(home string) ([]found, string, error) {
	for _, directory := range cyberduckDirectories(home) {
		files, err := filepath.Glob(filepath.Join(directory, "*"+cyberduckExtension))
		if err != nil || len(files) == 0 {
			continue
		}
		sort.Strings(files)
		entries := []found{}
		for _, file := range files {
			content, err := os.ReadFile(file)
			if err != nil {
				return nil, directory, fmt.Errorf("reading %s: %w", file, err)
			}
			entry, err := parseCyberduck(content)
			if err != nil {
				continue
			}
			entries = append(entries, entry)
		}
		return entries, directory, nil
	}
	return nil, "", nil
}

// parseCyberduck reads one bookmark. Bookmarks of protocols shuttle does
// not speak come back with a note and no protocol.
func parseCyberduck(content []byte) (found, error) {
	values, err := readPlistDictionary(content)
	if err != nil {
		return found{}, fmt.Errorf("reading the Cyberduck bookmark: %w", err)
	}
	host := values["Hostname"]
	port, _ := strconv.Atoi(values["Port"])
	name := values["Nickname"]
	if name == "" {
		name = host
	}
	connection := domain.Connection{
		Name:            name,
		Host:            host,
		Port:            port,
		User:            values["Username"],
		RemoteStartPath: values["Path"],
		Notes:           values["Notes"],
	}
	protocol := strings.ToLower(values["Protocol"])
	switch protocol {
	case "sftp":
		connection.Protocol = domain.ProtocolSFTP
		connection.Authentication = domain.AuthenticationAgent
		connection.SFTP = &domain.SFTPOptions{UseSSHConfiguration: true}
	case "ftp", "ftps":
		connection.Protocol = domain.ProtocolFTP
		encryption := domain.FTPEncryptionNone
		if protocol == "ftps" {
			encryption = domain.FTPEncryptionExplicit
		}
		connection.FTP = &domain.FTPOptions{Encryption: encryption, Passive: true, Encoding: "utf-8", TrustSystemCertificates: true}
		connection.Authentication = domain.AuthenticationPassword
		if values["Anonymous Login"] == "true" || strings.EqualFold(connection.User, "anonymous") {
			connection.Authentication = domain.AuthenticationAnonymous
			connection.User = ""
		}
	case "s3":
		connection.Protocol = domain.ProtocolS3
		options := &domain.S3Options{Provider: domain.ProviderAWS, Addressing: domain.AddressingAuto, AccessKeyID: connection.User, Region: values["Region"]}
		if lowered := strings.ToLower(host); host != "" && !strings.HasSuffix(lowered, "amazonaws.com") {
			options.Provider = domain.ProviderOther
			options.Endpoint = "https://" + host
		}
		applyR2(options, host)
		bucketPath := strings.Trim(connection.RemoteStartPath, "/")
		if options.Bucket != "" {
			// The bucket was in the host: the path is the prefix.
			connection.RemoteStartPath = strings.TrimSuffix("/"+bucketPath, "/")
		} else if bucketPath != "" {
			bucket, rest, _ := strings.Cut(bucketPath, "/")
			options.Bucket = bucket
			connection.RemoteStartPath = "/" + rest
			if rest == "" {
				connection.RemoteStartPath = ""
			}
		}
		connection.S3 = options
		connection.Authentication = domain.AuthenticationAccessKey
		connection.Host, connection.Port, connection.User = "", 0, ""
	default:
		return found{folder: cyberduckFolder, connection: connection, note: "Cyberduck protocol " + protocol + " is not supported"}, errUnsupportedProtocol
	}
	return found{folder: cyberduckFolder, connection: connection.WithDefaults()}, nil
}

// errUnsupportedProtocol tells a bookmark uses a protocol shuttle lacks.
var errUnsupportedProtocol = errors.New("unsupported protocol")

// readPlistDictionary reads the string, integer and boolean values of the
// top dictionary of an XML property list; nested values are skipped.
func readPlistDictionary(content []byte) (map[string]string, error) {
	decoder := xml.NewDecoder(strings.NewReader(string(content)))
	values := map[string]string{}
	depth := 0
	key := ""
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch element := token.(type) {
		case xml.StartElement:
			if element.Name.Local == "dict" || element.Name.Local == "array" {
				depth++
				if depth > 1 {
					key = ""
				}
				continue
			}
			if depth != 1 {
				continue
			}
			switch element.Name.Local {
			case "key":
				var text string
				if err := decoder.DecodeElement(&text, &element); err != nil {
					return nil, err
				}
				key = text
			case "string", "integer", "real", "date":
				var text string
				if err := decoder.DecodeElement(&text, &element); err != nil {
					return nil, err
				}
				if key != "" {
					values[key] = text
				}
				key = ""
			case "true", "false":
				if key != "" {
					values[key] = element.Name.Local
				}
				key = ""
			}
		case xml.EndElement:
			if element.Name.Local == "dict" || element.Name.Local == "array" {
				depth--
			}
		}
	}
	if len(values) == 0 {
		return nil, errUnknownFormat
	}
	return values, nil
}
