package importers

import (
	"reflect"
	"strings"
	"testing"

	"shuttle/src/domain"
)

// fileZillaServerXML writes one <Server> element.
func fileZillaServerXML(name string, protocol string, logon string, extra string) string {
	return `<Server>
	<Host>` + name + `.example.com</Host>
	<Port>2121</Port>
	<Protocol>` + protocol + `</Protocol>
	<Type>0</Type>
	<User>deploy</User>
	<Logontype>` + logon + `</Logontype>
	` + extra + `
	<Name>` + name + `</Name>
	<Comments>notes of ` + name + `</Comments>
	<LocalDir>/Users/me/Sites</LocalDir>
	<RemoteDir>1 0 3 var 3 www</RemoteDir>
	<SyncBrowsing>0</SyncBrowsing>
	` + name + `
</Server>
`
}

func fileZillaDocumentXML(servers string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<FileZilla3 version="3.68.1" platform="mac">
	<Servers>
` + servers + `
	</Servers>
</FileZilla3>
`
}

const base64Password = `<Pass encoding="base64">czNjcmV0</Pass>`

func TestParseFileZilla(t *testing.T) {
	tests := []struct {
		name, protocol, logon, extra string
		check                        func(t *testing.T, entry found)
	}{
		{"ftp-default", "0", "1", base64Password, func(t *testing.T, entry found) {
			expectFTP(t, entry, domain.FTPEncryptionExplicit, domain.AuthenticationPassword)
			expectSecrets(t, entry, map[string]string{domain.SecretPassword: "s3cret"})
		}},
		{"sftp-password", "1", "1", base64Password, func(t *testing.T, entry found) {
			if entry.connection.Protocol != domain.ProtocolSFTP || entry.connection.Authentication != domain.AuthenticationPassword {
				t.Fatalf("%+v", entry.connection)
			}
			expectSecrets(t, entry, map[string]string{domain.SecretPassword: "s3cret"})
		}},
		{"sftp-key", "1", "5", `<Keyfile>/Users/me/.ssh/id_ed25519</Keyfile>`, func(t *testing.T, entry found) {
			connection := entry.connection
			if connection.Authentication != domain.AuthenticationKeyFile || connection.SFTP.IdentityFile != "/Users/me/.ssh/id_ed25519" {
				t.Fatalf("%+v %+v", connection, connection.SFTP)
			}
			expectSecrets(t, entry, nil)
		}},
		{"sftp-ask", "1", "2", "", func(t *testing.T, entry found) {
			if entry.connection.Authentication != domain.AuthenticationPassword {
				t.Fatalf("%+v", entry.connection)
			}
			expectSecrets(t, entry, nil)
		}},
		{"ftps-implicit", "3", "1", base64Password, func(t *testing.T, entry found) {
			expectFTP(t, entry, domain.FTPEncryptionImplicit, domain.AuthenticationPassword)
		}},
		{"ftpes-explicit", "4", "1", base64Password, func(t *testing.T, entry found) {
			expectFTP(t, entry, domain.FTPEncryptionExplicit, domain.AuthenticationPassword)
		}},
		{"plain-ftp", "6", "1", base64Password, func(t *testing.T, entry found) {
			expectFTP(t, entry, domain.FTPEncryptionNone, domain.AuthenticationPassword)
		}},
		{"anonymous-ftp", "0", "0", "", func(t *testing.T, entry found) {
			expectFTP(t, entry, domain.FTPEncryptionExplicit, domain.AuthenticationAnonymous)
			if entry.connection.User != "" {
				t.Fatalf("anonymous keeps user %q", entry.connection.User)
			}
		}},
		{"protected", "1", "1", `<Pass encoding="crypt" pubkey="abc">ZW5jcnlwdGVk</Pass>`, func(t *testing.T, entry found) {
			expectSecrets(t, entry, nil)
			if !strings.Contains(entry.note, "master password") {
				t.Fatalf("note %q", entry.note)
			}
		}},
		{"s3-bucket", "7", "1", base64Password, func(t *testing.T, entry found) {
			connection := entry.connection
			if connection.Protocol != domain.ProtocolS3 || connection.Authentication != domain.AuthenticationAccessKey ||
				connection.S3.AccessKeyID != "deploy" || connection.S3.Provider != domain.ProviderOther ||
				connection.S3.Endpoint != "https://s3-bucket.example.com" || connection.Host != "" || connection.User != "" {
				t.Fatalf("%+v %+v", connection, connection.S3)
			}
			expectSecrets(t, entry, map[string]string{domain.SecretSecretAccessKey: "s3cret"})
		}},
	}

	servers := ""
	for _, test := range tests {
		servers += fileZillaServerXML(test.name, test.protocol, test.logon, test.extra)
	}
	servers += fileZillaServerXML("webdav", "9", "1", "")
	entries, err := parseFileZilla([]byte(fileZillaDocumentXML(servers)))
	if err != nil {
		t.Fatal(err)
	}
	indexed := byName(entries)
	if _, present := indexed["webdav"]; present || len(entries) != len(tests) {
		t.Fatalf("expected %d entries without webdav, got %v", len(tests), namesOf(entries))
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			entry, present := indexed[test.name]
			if !present {
				t.Fatalf("missing, got %v", namesOf(entries))
			}
			if test.protocol != "7" {
				connection := entry.connection
				if connection.Host != test.name+".example.com" || connection.Port != 2121 {
					t.Fatalf("address %s:%d", connection.Host, connection.Port)
				}
				if connection.RemoteStartPath != "/var/www" || connection.LocalStartPath != "/Users/me/Sites" || connection.Notes != "notes of "+test.name {
					t.Fatalf("paths %q %q notes %q", connection.RemoteStartPath, connection.LocalStartPath, connection.Notes)
				}
			}
			if entry.folder != fileZillaFolder {
				t.Fatalf("folder %q", entry.folder)
			}
			test.check(t, entry)
		})
	}
}

func TestParseFileZillaFlattensNestedFolders(t *testing.T) {
	document := fileZillaDocumentXML(fileZillaServerXML("top", "1", "0", "") + `
		<Folder expanded="1">Work
` + fileZillaServerXML("work-site", "1", "0", "") + `
			<Folder>Clients
` + fileZillaServerXML("client-site", "1", "0", "") + `
			</Folder>
		</Folder>`)
	entries, err := parseFileZilla([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	folders := map[string]string{}
	for _, entry := range entries {
		folders[entry.connection.Name] = entry.folder
	}
	expected := map[string]string{"top": "FileZilla", "work-site": "Work", "client-site": "Work / Clients"}
	if !reflect.DeepEqual(folders, expected) {
		t.Fatalf("folders %v, expected %v", folders, expected)
	}
}

func TestParseFileZillaNameFallsBackToText(t *testing.T) {
	document := fileZillaDocumentXML(`<Server><Host>old.example.com</Host><Protocol>1</Protocol><Logontype>0</Logontype>legacy name</Server>`)
	entries, err := parseFileZilla([]byte(document))
	if err != nil || len(entries) != 1 || entries[0].connection.Name != "legacy name" {
		t.Fatalf("entries %v, error %v", namesOf(entries), err)
	}
}

func TestParseFileZillaRefusesBrokenXML(t *testing.T) {
	if _, err := parseFileZilla([]byte("<FileZilla3><Servers><Server>")); err == nil {
		t.Fatal("broken XML was accepted")
	}
}

func TestDecodeFileZillaPath(t *testing.T) {
	tests := []struct{ encoded, expected string }{
		{"1 0 3 var 3 www", "/var/www"},
		{"1 0", "/"},
		{"1 0 7 my docs 4 site", "/my docs/site"},
		{"1 0 4 caf\u00e9", "/caf\u00e9"},
		{"", ""},
		{"1 0 9 short", ""},
		{"x y", ""},
	}
	for _, test := range tests {
		if got := decodeFileZillaPath(test.encoded); got != test.expected {
			t.Errorf("decodeFileZillaPath(%q) = %q, expected %q", test.encoded, got, test.expected)
		}
	}
}

func expectFTP(t *testing.T, entry found, encryption string, authentication string) {
	t.Helper()
	connection := entry.connection
	if connection.Protocol != domain.ProtocolFTP || connection.FTP == nil || connection.FTP.Encryption != encryption || connection.Authentication != authentication {
		t.Fatalf("connection %+v options %+v", connection, connection.FTP)
	}
}

func expectSecrets(t *testing.T, entry found, expected map[string]string) {
	t.Helper()
	if len(expected) == 0 && len(entry.secrets) == 0 {
		return
	}
	if !reflect.DeepEqual(entry.secrets, expected) {
		t.Fatalf("secrets %v, expected %v", entry.secrets, expected)
	}
}
