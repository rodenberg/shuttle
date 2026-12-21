package importers

import (
	"errors"
	"testing"

	"shuttle/src/domain"
)

func TestParseCyberduck(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]string
		check  func(t *testing.T, connection domain.Connection)
	}{
		{"sftp", map[string]string{"Protocol": "sftp", "Hostname": "prod.example.com", "Port": "2222", "Username": "deploy", "Path": "/var/www", "Nickname": "Prod"}, func(t *testing.T, connection domain.Connection) {
			if connection.Name != "Prod" || connection.Protocol != domain.ProtocolSFTP || connection.Host != "prod.example.com" || connection.Port != 2222 ||
				connection.User != "deploy" || connection.RemoteStartPath != "/var/www" || connection.Authentication != domain.AuthenticationAgent {
				t.Fatalf("%+v", connection)
			}
		}},
		{"ftp", map[string]string{"Protocol": "ftp", "Hostname": "ftp.example.com", "Username": "me"}, func(t *testing.T, connection domain.Connection) {
			if connection.Name != "ftp.example.com" || connection.Protocol != domain.ProtocolFTP || connection.FTP.Encryption != domain.FTPEncryptionNone || connection.Authentication != domain.AuthenticationPassword {
				t.Fatalf("%+v %+v", connection, connection.FTP)
			}
		}},
		{"ftps", map[string]string{"Protocol": "ftps", "Hostname": "secure.example.com", "Username": "me"}, func(t *testing.T, connection domain.Connection) {
			if connection.Protocol != domain.ProtocolFTP || connection.FTP.Encryption != domain.FTPEncryptionExplicit {
				t.Fatalf("%+v %+v", connection, connection.FTP)
			}
		}},
		{"anonymous", map[string]string{"Protocol": "ftp", "Hostname": "mirror.example.com", "Username": "anonymous", "Anonymous Login": "true"}, func(t *testing.T, connection domain.Connection) {
			if connection.Authentication != domain.AuthenticationAnonymous || connection.User != "" {
				t.Fatalf("%+v", connection)
			}
		}},
		{"s3 with bucket", map[string]string{"Protocol": "s3", "Hostname": "s3.amazonaws.com", "Username": "AKIAEXAMPLE", "Path": "/data-exports/warehouse/2026", "Nickname": "Exports", "Region": "us-east-1"}, func(t *testing.T, connection domain.Connection) {
			options := connection.S3
			if connection.Protocol != domain.ProtocolS3 || connection.Authentication != domain.AuthenticationAccessKey || options.Provider != domain.ProviderAWS ||
				options.AccessKeyID != "AKIAEXAMPLE" || options.Bucket != "data-exports" || connection.RemoteStartPath != "/warehouse/2026" ||
				options.Region != "us-east-1" || connection.Host != "" || connection.User != "" {
				t.Fatalf("%+v %+v", connection, options)
			}
		}},
		{"cloudflare r2", map[string]string{"Protocol": "s3", "Hostname": "abc123.r2.cloudflarestorage.com", "Username": "r2key", "Path": "/photos/2026"}, func(t *testing.T, connection domain.Connection) {
			options := connection.S3
			if options.Provider != domain.ProviderR2 || options.AccountID != "abc123" || options.Endpoint != "" || options.Region != "" || options.Bucket != "photos" || connection.RemoteStartPath != "/2026" {
				t.Fatalf("%+v %+v", connection, options)
			}
			if err := connection.Validate(); err != nil {
				t.Fatal(err)
			}
		}},
		{"cloudflare r2 bucket in the host", map[string]string{"Protocol": "s3", "Hostname": "photos.abc123.eu.r2.cloudflarestorage.com", "Username": "r2key", "Path": "/2026"}, func(t *testing.T, connection domain.Connection) {
			options := connection.S3
			if options.Provider != domain.ProviderR2 || options.Endpoint != "https://abc123.eu.r2.cloudflarestorage.com" || options.Bucket != "photos" || connection.RemoteStartPath != "/2026" {
				t.Fatalf("%+v %+v", connection, options)
			}
		}},
		{"s3 compatible bucket only", map[string]string{"Protocol": "s3", "Hostname": "minio.example.com", "Username": "minio", "Path": "/backups"}, func(t *testing.T, connection domain.Connection) {
			options := connection.S3
			if options.Provider != domain.ProviderOther || options.Endpoint != "https://minio.example.com" || options.Bucket != "backups" || connection.RemoteStartPath != "" {
				t.Fatalf("%+v %+v", connection, options)
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			entry, err := parseCyberduck([]byte(duckBookmark(test.values)))
			if err != nil {
				t.Fatal(err)
			}
			if entry.folder != cyberduckFolder {
				t.Fatalf("folder %q", entry.folder)
			}
			test.check(t, entry.connection)
		})
	}
}

func TestParseCyberduckRefusesUnsupportedProtocol(t *testing.T) {
	entry, err := parseCyberduck([]byte(duckBookmark(map[string]string{"Protocol": "dav", "Hostname": "dav.example.com"})))
	if !errors.Is(err, errUnsupportedProtocol) || entry.note == "" {
		t.Fatalf("error %v note %q", err, entry.note)
	}
}

func TestReadPlistDictionarySkipsNestedValues(t *testing.T) {
	values, err := readPlistDictionary([]byte(`<plist><dict>
		<key>Protocol</key><string>sftp</string>
		<key>Nested</key><dict><key>Hostname</key><string>wrong</string></dict>
		<key>Port</key><integer>22</integer>
		<key>Anonymous Login</key><true/>
		<key>Hostname</key><string>right</string>
	</dict></plist>`))
	if err != nil {
		t.Fatal(err)
	}
	if values["Protocol"] != "sftp" || values["Hostname"] != "right" || values["Port"] != "22" || values["Anonymous Login"] != "true" {
		t.Fatalf("values %v", values)
	}
	if _, err := readPlistDictionary([]byte(`<plist><dict></dict></plist>`)); err == nil {
		t.Fatal("an empty dictionary was accepted")
	}
}

func TestReadCyberduckInstalledSkipsUnsupported(t *testing.T) {
	home := t.TempDir()
	directory := "Library/Group Containers/G69SCX94XU.duck/Library/Application Support/duck/Bookmarks/"
	writeFile(t, home, directory+"a.duck", duckBookmark(map[string]string{"Protocol": "sftp", "Hostname": "one.example.com"}))
	writeFile(t, home, directory+"b.duck", duckBookmark(map[string]string{"Protocol": "dropbox", "Hostname": "dropbox.com"}))
	writeFile(t, home, directory+"c.duck", duckBookmark(map[string]string{"Protocol": "ftp", "Hostname": "two.example.com"}))
	entries, location, err := readCyberduckInstalled(home)
	if err != nil || location == "" {
		t.Fatalf("location %q error %v", location, err)
	}
	if names := namesOf(entries); len(names) != 2 || names[0] != "one.example.com" || names[1] != "two.example.com" {
		t.Fatalf("names %v", names)
	}
}
