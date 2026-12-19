package importers

import (
	"path/filepath"
	"testing"

	"shuttle/src/shared/failures"
)

const exportFixture = `{
  "version": 1,
  "folders": [{"id": "f1", "name": "Work"}],
  "connections": [
    {"id": "c1", "folderId": "f1", "name": "prod-web-01", "protocol": "sftp", "host": "10.20.4.17", "user": "deploy", "authentication": "agent", "hasSecret": true},
    {"id": "c2", "name": "data-exports", "protocol": "s3", "authentication": "profile", "s3": {"provider": "aws", "profile": "prod", "region": "us-east-1"}}
  ]
}`

func TestParseExportMatchesFoldersByName(t *testing.T) {
	entries, err := parseExport([]byte(exportFixture))
	if err != nil {
		t.Fatal(err)
	}
	indexed := byName(entries)
	prod := indexed["prod-web-01"]
	if prod.folder != "Work" || prod.connection.ID != "" || prod.connection.FolderID != "" || prod.connection.HasSecret || prod.connection.Host != "10.20.4.17" {
		t.Fatalf("prod %+v in %q", prod.connection, prod.folder)
	}
	exports := indexed["data-exports"]
	if exports.folder != "" || exports.connection.S3 == nil || exports.connection.S3.Profile != "prod" {
		t.Fatalf("exports %+v", exports.connection)
	}
}

func TestParseExportRefusesNewerVersion(t *testing.T) {
	_, err := parseExport([]byte(`{"version": 2, "connections": []}`))
	if !failures.Is(err, failures.KindInvalidInput) {
		t.Fatalf("error %v", err)
	}
}

func TestReadFileDetectsFormat(t *testing.T) {
	home := t.TempDir()
	tests := []struct {
		name, file, content string
		expectedNames       []string
		failure             failures.Kind
	}{
		{"cyberduck by extension", "site.duck", duckBookmark(map[string]string{"Protocol": "sftp", "Hostname": "duck.example.com"}), []string{"duck.example.com"}, ""},
		{"unsupported cyberduck", "dav.duck", duckBookmark(map[string]string{"Protocol": "dav", "Hostname": "dav.example.com"}), nil, failures.KindNotSupported},
		{"export by content", "connections.json", exportFixture, []string{"prod-web-01", "data-exports"}, ""},
		{"filezilla by content", "sitemanager.xml", fileZillaDocumentXML(fileZillaServerXML("zilla", "1", "0", "")), []string{"zilla"}, ""},
		{"plist without extension", "bookmark.plist", duckBookmark(map[string]string{"Protocol": "ftps", "Hostname": "plist.example.com"}), []string{"plist.example.com"}, ""},
		{"broken export", "broken.json", "{not json", nil, failures.KindInvalidInput},
		{"unknown", "notes.txt", "hello", nil, failures.KindInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := writeFile(t, home, test.file, test.content)
			entries, err := readFile(path)
			if test.failure != "" {
				if !failures.Is(err, test.failure) {
					t.Fatalf("error %v, expected %s", err, test.failure)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			names := namesOf(entries)
			if len(names) != len(test.expectedNames) {
				t.Fatalf("names %v, expected %v", names, test.expectedNames)
			}
			for index := range names {
				if names[index] != test.expectedNames[index] {
					t.Fatalf("names %v, expected %v", names, test.expectedNames)
				}
			}
		})
	}
	if _, err := readFile(filepath.Join(home, "missing.xml")); !failures.Is(err, failures.KindNotFound) {
		t.Fatalf("missing file: %v", err)
	}
}
