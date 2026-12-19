// Package importers finds the connections of other tools on this computer
// (OpenSSH, AWS profiles, FileZilla, Cyberduck) or in a dropped file, and
// saves the ones the user picks. Nothing is imported without the user
// pressing Import, and secrets never reach the frontend.
package importers

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"shuttle/src/domain"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/failures"
)

// Sources of an import.
const (
	SourceSSH       = "ssh"
	SourceAWS       = "aws"
	SourceFileZilla = "filezilla"
	SourceCyberduck = "cyberduck"
	SourceFile      = "file"
)

// ConnectionStore saves what the import creates.
type ConnectionStore interface {
	Connections() ([]domain.Connection, error)
	Folders() ([]domain.Folder, error)
	// EnsureFolder creates a folder, or returns the existing one of that
	// name (case-insensitive).
	EnsureFolder(name string) (domain.Folder, error)
	// ImportConnection saves a new connection and its secrets (names such
	// as domain.SecretPassword).
	ImportConnection(connection domain.Connection, secrets map[string]string) (domain.Connection, error)
}

// Candidate is one connection an import would create. It carries no secret.
type Candidate struct {
	// Key identifies the candidate within one reading of its source.
	Key        string            `json:"key"`
	Source     string            `json:"source"`
	Folder     string            `json:"folder"`
	Connection domain.Connection `json:"connection"`
	// HasPassword tells a secret would be moved into the Keychain.
	HasPassword bool `json:"hasPassword"`
	// AlreadyExists tells a saved connection has the same address or name.
	AlreadyExists bool   `json:"alreadyExists"`
	Note          string `json:"note"`
}

// Discovery is a source found on this computer.
type Discovery struct {
	Source   string `json:"source"`
	Label    string `json:"label"`
	Count    int    `json:"count"`
	Location string `json:"location"`
}

// ImportResult tells what an import did.
type ImportResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Failures []string `json:"failures"`
}

// found is a connection read from a source, with its secrets.
type found struct {
	folder     string
	connection domain.Connection
	secrets    map[string]string
	note       string
}

// Service lets the frontend discover, preview and import connections.
type Service struct {
	store     ConnectionStore
	home      string
	publisher eventbus.Publisher
}

// NewService returns the import service reading the files under home.
func NewService(store ConnectionStore, home string, publisher eventbus.Publisher) *Service {
	return &Service{store: store, home: home, publisher: publisher}
}

// Discover tells which sources exist on this computer and how many
// connections each holds.
func (service *Service) Discover() []Discovery {
	discoveries := []Discovery{}
	for _, source := range []string{SourceSSH, SourceAWS, SourceFileZilla, SourceCyberduck} {
		entries, location, err := service.read(source, "")
		if err != nil || len(entries) == 0 {
			continue
		}
		discoveries = append(discoveries, Discovery{Source: source, Label: sourceLabel(source), Count: len(entries), Location: location})
	}
	return discoveries
}

// Preview lists what importing a source would create.
func (service *Service) Preview(source string) ([]Candidate, error) {
	entries, _, err := service.read(source, "")
	if err != nil {
		return nil, err
	}
	return service.candidates(source, entries)
}

// PreviewFile lists what importing a dropped file would create: a FileZilla
// sitemanager.xml, a Cyberduck .duck bookmark or a shuttle export.
func (service *Service) PreviewFile(path string) ([]Candidate, error) {
	entries, _, err := service.read(SourceFile, path)
	if err != nil {
		return nil, err
	}
	return service.candidates(SourceFile, entries)
}

// Import reads the source again and saves the candidates whose keys are
// given. Path is the file of a "file" source.
func (service *Service) Import(source string, path string, keys []string) (ImportResult, error) {
	entries, _, err := service.read(source, path)
	if err != nil {
		return ImportResult{}, err
	}
	existing, err := service.store.Connections()
	if err != nil {
		return ImportResult{}, fmt.Errorf("reading the saved connections: %w", err)
	}
	names := newNameRegistry(existing)
	byKey := map[string]found{}
	for index, entry := range entries {
		byKey[candidateKey(index, entry)] = entry
	}

	result := ImportResult{Failures: []string{}}
	folderIDs := map[string]string{}
	for _, key := range keys {
		entry, present := byKey[key]
		if !present {
			result.Skipped++
			continue
		}
		connection := entry.connection
		connection.ID = ""
		connection.Name = names.unique(connection.Name)
		if entry.folder != "" {
			folderID, known := folderIDs[strings.ToLower(entry.folder)]
			if !known {
				folder, err := service.store.EnsureFolder(entry.folder)
				if err != nil {
					result.Failures = append(result.Failures, fmt.Sprintf("%s: %s", connection.Name, failures.MessageOf(err)))
					continue
				}
				folderID = folder.ID
				folderIDs[strings.ToLower(entry.folder)] = folderID
			}
			connection.FolderID = folderID
		}
		if _, err := service.store.ImportConnection(connection, entry.secrets); err != nil {
			result.Failures = append(result.Failures, fmt.Sprintf("%s: %s", connection.Name, failures.MessageOf(err)))
			continue
		}
		result.Imported++
	}
	if result.Imported > 0 && service.publisher != nil {
		service.publisher.Publish(domain.EventConnectionsChanged, domain.ConnectionsChangedEvent{})
	}
	return result, nil
}

// read returns the connections of a source and where they were read from.
func (service *Service) read(source string, path string) ([]found, string, error) {
	switch source {
	case SourceSSH:
		return readOpenSSH(service.home)
	case SourceAWS:
		return readAWS(service.home)
	case SourceFileZilla:
		return readFileZillaInstalled(service.home)
	case SourceCyberduck:
		return readCyberduckInstalled(service.home)
	case SourceFile:
		if strings.TrimSpace(path) == "" {
			return nil, "", failures.New(failures.KindInvalidInput, "No file was given")
		}
		entries, err := readFile(path)
		return entries, path, err
	}
	return nil, "", failures.New(failures.KindInvalidInput, "Unknown import source "+source)
}

// candidates describes entries for the frontend, without their secrets.
func (service *Service) candidates(source string, entries []found) ([]Candidate, error) {
	existing, err := service.store.Connections()
	if err != nil {
		return nil, fmt.Errorf("reading the saved connections: %w", err)
	}
	names := newNameRegistry(existing)
	candidates := make([]Candidate, 0, len(entries))
	for index, entry := range entries {
		connection := entry.connection
		alreadyExists := matchesExisting(connection, existing)
		connection.Name = names.unique(connection.Name)
		candidates = append(candidates, Candidate{
			Key:           candidateKey(index, entry),
			Source:        source,
			Folder:        entry.folder,
			Connection:    connection,
			HasPassword:   len(entry.secrets) > 0,
			AlreadyExists: alreadyExists,
			Note:          entry.note,
		})
	}
	return candidates, nil
}

// candidateKey is stable as long as the source does not change.
func candidateKey(index int, entry found) string {
	return strconv.Itoa(index) + ":" + entry.connection.Name
}

func sourceLabel(source string) string {
	switch source {
	case SourceSSH:
		return "OpenSSH configuration"
	case SourceAWS:
		return "AWS profiles"
	case SourceFileZilla:
		return "FileZilla sites"
	case SourceCyberduck:
		return "Cyberduck bookmarks"
	}
	return "File"
}

// errUnknownFormat tells a dropped file is none of the known formats.
var errUnknownFormat = errors.New("unknown format")
