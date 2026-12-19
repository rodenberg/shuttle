package importers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// exportFormatVersion is the version of the export this build reads.
const exportFormatVersion = 1

// exportDocument is the file the connections feature exports, without
// secrets.
type exportDocument struct {
	Version     int                 `json:"version"`
	Folders     []domain.Folder     `json:"folders"`
	Connections []domain.Connection `json:"connections"`
}

// parseExport reads a shuttle export: folders are matched by name, and
// every connection gets a new identifier when saved.
func parseExport(content []byte) ([]found, error) {
	var document exportDocument
	if err := json.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("reading the export: %w", err)
	}
	if document.Version > exportFormatVersion {
		return nil, failures.New(failures.KindInvalidInput, "This export was made by a newer version of shuttle")
	}
	folderNames := map[string]string{}
	for _, folder := range document.Folders {
		folderNames[folder.ID] = folder.Name
	}
	entries := []found{}
	for _, connection := range document.Connections {
		folder := folderNames[connection.FolderID]
		connection.ID = ""
		connection.FolderID = ""
		connection.HasSecret = false
		entries = append(entries, found{folder: folder, connection: connection.WithDefaults()})
	}
	return entries, nil
}

// readFile detects the format of a dropped file: a Cyberduck bookmark, a
// FileZilla site manager or a shuttle export.
func readFile(path string) ([]found, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, failures.Wrap(failures.KindNotFound, "Cannot read "+path, err)
	}
	trimmed := bytes.TrimSpace(content)
	extension := strings.ToLower(filepath.Ext(path))
	switch {
	case extension == cyberduckExtension:
		entry, err := parseCyberduck(content)
		if err != nil && err != errUnsupportedProtocol {
			return nil, failures.Wrap(failures.KindInvalidInput, "This is not a Cyberduck bookmark", err)
		}
		if err == errUnsupportedProtocol {
			return nil, failures.New(failures.KindNotSupported, entry.note)
		}
		return []found{entry}, nil
	case bytes.HasPrefix(trimmed, []byte("{")):
		entries, err := parseExport(content)
		if err != nil {
			return nil, failures.Wrap(failures.KindInvalidInput, "This is not a shuttle export", err)
		}
		return entries, nil
	case bytes.Contains(content, []byte("<FileZilla")):
		entries, err := parseFileZilla(content)
		if err != nil {
			return nil, failures.Wrap(failures.KindInvalidInput, "This is not a FileZilla site manager file", err)
		}
		return entries, nil
	case bytes.Contains(content, []byte("<plist")):
		entry, err := parseCyberduck(content)
		if err != nil {
			return nil, failures.Wrap(failures.KindInvalidInput, "This is not a Cyberduck bookmark", err)
		}
		return []found{entry}, nil
	}
	return nil, failures.Wrap(failures.KindInvalidInput, "Shuttle cannot read this file: drop a FileZilla sitemanager.xml, a Cyberduck .duck bookmark or a shuttle export", errUnknownFormat)
}
