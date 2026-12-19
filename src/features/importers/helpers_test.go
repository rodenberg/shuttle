package importers

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"shuttle/src/domain"
	"shuttle/src/shared/eventbus"
)

// writeFile writes a fixture under the temporary home, creating folders.
func writeFile(t *testing.T, home string, relative string, content string) string {
	t.Helper()
	path := filepath.Join(home, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// importCall is one ImportConnection the fake store received.
type importCall struct {
	connection domain.Connection
	secrets    map[string]string
}

// fakeStore keeps connections in memory and records what it is asked.
type fakeStore struct {
	connections []domain.Connection
	folders     []domain.Folder
	ensured     []string
	imported    []importCall
	// refuse makes ImportConnection fail for this name.
	refuse string
}

func (store *fakeStore) Connections() ([]domain.Connection, error) {
	return append([]domain.Connection{}, store.connections...), nil
}

func (store *fakeStore) Folders() ([]domain.Folder, error) {
	return append([]domain.Folder{}, store.folders...), nil
}

func (store *fakeStore) EnsureFolder(name string) (domain.Folder, error) {
	store.ensured = append(store.ensured, name)
	for _, folder := range store.folders {
		if strings.EqualFold(folder.Name, name) {
			return folder, nil
		}
	}
	folder := domain.Folder{ID: "folder-" + name, Name: name}
	store.folders = append(store.folders, folder)
	return folder, nil
}

func (store *fakeStore) ImportConnection(connection domain.Connection, secrets map[string]string) (domain.Connection, error) {
	if connection.Name == store.refuse {
		return domain.Connection{}, fmt.Errorf("refused %s", connection.Name)
	}
	connection.ID = fmt.Sprintf("connection-%d", len(store.connections)+1)
	store.connections = append(store.connections, connection)
	store.imported = append(store.imported, importCall{connection: connection, secrets: secrets})
	return connection, nil
}

// recordingPublisher keeps the names of the published events.
type recordingPublisher struct {
	events []string
}

func (publisher *recordingPublisher) Publish(name string, _ any) {
	publisher.events = append(publisher.events, name)
}

var _ eventbus.Publisher = (*recordingPublisher)(nil)

// namesOf returns the connection names of found entries, in order.
func namesOf(entries []found) []string {
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.connection.Name)
	}
	return names
}

// byName indexes found entries by connection name.
func byName(entries []found) map[string]found {
	indexed := map[string]found{}
	for _, entry := range entries {
		indexed[entry.connection.Name] = entry
	}
	return indexed
}

func sortedKeys(values map[string]string) []string {
	keys := []string{}
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// duckBookmark writes a Cyberduck bookmark property list.
func duckBookmark(values map[string]string) string {
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	for _, key := range sortedKeys(values) {
		builder.WriteString("\t<key>" + key + "</key>\n\t<string>" + values[key] + "</string>\n")
	}
	builder.WriteString(`	<key>Upload Filter</key>
	<dict>
		<key>Protocol</key>
		<string>ignored-nested</string>
	</dict>
	<key>Download Folder</key>
	<array>
		<string>ignored</string>
	</array>
</dict>
</plist>
`)
	return builder.String()
}
