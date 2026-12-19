package domain

import (
	"strings"
	"testing"

	"shuttle/src/shared/failures"
)

func TestConnectionValidate(t *testing.T) {
	valid := Connection{Name: "prod", Protocol: ProtocolSFTP, Host: "example.com"}.WithDefaults()
	tests := []struct {
		name    string
		change  func(Connection) Connection
		problem string
	}{
		{"valid", func(c Connection) Connection { return c }, ""},
		{"no name", func(c Connection) Connection { c.Name = " "; return c }, "name"},
		{"no host", func(c Connection) Connection { c.Host = ""; return c }, "host"},
		{"bad port", func(c Connection) Connection { c.Port = 70000; return c }, "port"},
		{"bad color", func(c Connection) Connection { c.Color = "pink"; return c }, "color"},
		{"too many transfers", func(c Connection) Connection { c.MaximumTransfers = 11; return c }, "transfers"},
		{"unknown protocol", func(c Connection) Connection { c.Protocol = "scp"; return c }, "protocol"},
		{"s3 needs an access key id", func(Connection) Connection {
			return Connection{Name: "b", Protocol: ProtocolS3, Authentication: AuthenticationAccessKey, S3: &S3Options{Provider: ProviderAWS}}
		}, "access key"},
		{"minio needs an endpoint", func(Connection) Connection {
			return Connection{Name: "m", Protocol: ProtocolS3, Authentication: AuthenticationProfile, S3: &S3Options{Provider: ProviderMinIO}}
		}, "endpoint"},
		{"r2 needs an account", func(Connection) Connection {
			return Connection{Name: "r", Protocol: ProtocolS3, Authentication: AuthenticationProfile, S3: &S3Options{Provider: ProviderR2}}
		}, "account"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.change(valid).Validate()
			if test.problem == "" {
				if err != nil {
					t.Fatalf("unexpected %v", err)
				}
				return
			}
			if !failures.Is(err, failures.KindInvalidInput) || !strings.Contains(failures.MessageOf(err), test.problem) {
				t.Fatalf("got %v, expected a problem about %q", err, test.problem)
			}
		})
	}
}

func TestEffectivePort(t *testing.T) {
	tests := []struct {
		connection Connection
		port       int
	}{
		{Connection{Protocol: ProtocolSFTP}, 22},
		{Connection{Protocol: ProtocolFTP}, 21},
		{Connection{Protocol: ProtocolFTP, FTP: &FTPOptions{Encryption: FTPEncryptionImplicit}}, 990},
		{Connection{Protocol: ProtocolSFTP, Port: 2222}, 2222},
		{Connection{Protocol: ProtocolS3}, 0},
	}
	for _, test := range tests {
		if got := test.connection.EffectivePort(); got != test.port {
			t.Errorf("%+v: port %d, expected %d", test.connection, got, test.port)
		}
	}
}

func TestWithDefaults(t *testing.T) {
	sftp := Connection{Protocol: ProtocolSFTP}.WithDefaults()
	if sftp.SFTP == nil || !sftp.SFTP.UseSSHConfiguration || sftp.Authentication != AuthenticationAgent {
		t.Errorf("sftp defaults %+v", sftp)
	}
	ftp := Connection{Protocol: ProtocolFTP}.WithDefaults()
	if ftp.FTP == nil || ftp.FTP.Encryption != FTPEncryptionExplicit || !ftp.FTP.Passive || ftp.FTP.Encoding != "utf-8" {
		t.Errorf("ftp defaults %+v", ftp.FTP)
	}
	s3 := Connection{Protocol: ProtocolS3}.WithDefaults()
	if s3.S3 == nil || s3.S3.Provider != ProviderAWS || s3.S3.Addressing != AddressingAuto || s3.Authentication != AuthenticationAccessKey {
		t.Errorf("s3 defaults %+v", s3.S3)
	}
}

func TestAddress(t *testing.T) {
	tests := []struct {
		connection Connection
		address    string
	}{
		{Connection{Protocol: ProtocolSFTP, User: "deploy", Host: "10.0.0.1", Port: 2222}, "sftp://deploy@10.0.0.1:2222"},
		{Connection{Protocol: ProtocolFTP, Host: "ftp.example", FTP: &FTPOptions{Encryption: FTPEncryptionExplicit}}, "ftps://ftp.example"},
		{Connection{Protocol: ProtocolFTP, Host: "ftp.example", FTP: &FTPOptions{Encryption: FTPEncryptionNone}}, "ftp://ftp.example"},
		{Connection{Protocol: ProtocolS3, S3: &S3Options{Bucket: "data"}}, "s3://data"},
	}
	for _, test := range tests {
		if got := test.connection.Address(); got != test.address {
			t.Errorf("address %q, expected %q", got, test.address)
		}
	}
}

func TestResolveEndpointAndRegion(t *testing.T) {
	tests := []struct {
		options  S3Options
		endpoint string
		region   string
	}{
		{S3Options{Provider: ProviderAWS, Region: "eu-west-1"}, "", "eu-west-1"},
		{S3Options{Provider: ProviderAWS}, "", "us-east-1"},
		{S3Options{Provider: ProviderR2, AccountID: "abc"}, "https://abc.r2.cloudflarestorage.com", "auto"},
		{S3Options{Provider: ProviderB2, Region: "us-west-004"}, "https://s3.us-west-004.backblazeb2.com", "us-west-004"},
		{S3Options{Provider: ProviderWasabi, Region: "eu-central-1"}, "https://s3.eu-central-1.wasabisys.com", "eu-central-1"},
		{S3Options{Provider: ProviderSpaces, Region: "fra1"}, "https://fra1.digitaloceanspaces.com", "fra1"},
		{S3Options{Provider: ProviderMinIO, Endpoint: "http://localhost:9000/"}, "http://localhost:9000", "us-east-1"},
	}
	for _, test := range tests {
		if got := test.options.ResolveEndpoint(); got != test.endpoint {
			t.Errorf("%s: endpoint %q, expected %q", test.options.Provider, got, test.endpoint)
		}
		if got := test.options.ResolveRegion(); got != test.region {
			t.Errorf("%s: region %q, expected %q", test.options.Provider, got, test.region)
		}
	}
}

func TestUsePathStyle(t *testing.T) {
	tests := []struct {
		options S3Options
		path    bool
	}{
		{S3Options{Provider: ProviderAWS}, false},
		{S3Options{Provider: ProviderMinIO}, true},
		{S3Options{Provider: ProviderAWS, Addressing: AddressingPath}, true},
		{S3Options{Provider: ProviderOther, Endpoint: "http://127.0.0.1:9000"}, true},
		{S3Options{Provider: ProviderOther, Endpoint: "https://s3.example.com"}, false},
	}
	for _, test := range tests {
		if got := test.options.UsePathStyle(); got != test.path {
			t.Errorf("%+v: path style %v", test.options, got)
		}
	}
}

func TestThemeValidate(t *testing.T) {
	theme := Theme{Identifier: "x", Name: "X", Appearance: AppearanceDark, Tokens: map[string]string{"--color-accent": "#fff"}}
	if err := theme.Validate(); err != nil {
		t.Fatal(err)
	}
	theme.Tokens = map[string]string{"color": "#fff"}
	if theme.Validate() == nil {
		t.Fatal("a token without -- is refused")
	}
	theme.Tokens = map[string]string{"--color": "red; } body { display: none"}
	if theme.Validate() == nil {
		t.Fatal("a value escaping its declaration is refused")
	}
}

func TestEntryIsFolder(t *testing.T) {
	if !(Entry{Kind: EntryLink, LinkToFolder: true}).IsFolder() || (Entry{Kind: EntryLink}).IsFolder() || !(Entry{Kind: EntryBucket}).IsFolder() {
		t.Fatal("folder kinds")
	}
}
