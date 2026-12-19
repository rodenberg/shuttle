package importers

import (
	"reflect"
	"testing"

	"shuttle/src/domain"
)

const sshConfigurationFixture = `Include config.d/*

Host prod-web
  HostName 10.20.4.17
  User deploy
  Port 2222

Host *.internal
  User admin

Host staging bastion !excluded
  HostName staging.example.com

Host *
  ServerAliveInterval 30
`

const sshIncludedFixture = `Host extra
  HostName extra.example.com
`

func TestReadOpenSSHKeepsAliases(t *testing.T) {
	home := t.TempDir()
	writeFile(t, home, ".ssh/config", sshConfigurationFixture)
	writeFile(t, home, ".ssh/config.d/extra", sshIncludedFixture)

	entries, location, err := readOpenSSH(home)
	if err != nil {
		t.Fatal(err)
	}
	if location == "" {
		t.Fatal("no location")
	}
	expected := []string{"extra", "prod-web", "staging", "bastion"}
	if got := namesOf(entries); !reflect.DeepEqual(got, expected) {
		t.Fatalf("aliases %v, expected %v", got, expected)
	}
	for _, entry := range entries {
		connection := entry.connection
		if connection.Protocol != domain.ProtocolSFTP || connection.Host != connection.Name ||
			connection.Authentication != domain.AuthenticationAgent || connection.Port != 0 || connection.User != "" ||
			connection.SFTP == nil || !connection.SFTP.UseSSHConfiguration || entry.folder != sshFolder {
			t.Fatalf("connection %+v in folder %q keeps no alias", connection, entry.folder)
		}
	}
}

func TestReadOpenSSHWithoutConfiguration(t *testing.T) {
	entries, _, err := readOpenSSH(t.TempDir())
	if err != nil || len(entries) != 0 {
		t.Fatalf("entries %v, error %v", entries, err)
	}
}

const awsConfigFixture = `[default]
region = us-east-1

[profile prod]
region = eu-west-1

[profile corp]
sso_session = corp
sso_account_id = 123456789012
sso_role_name = Admin

[sso-session corp]
sso_region = us-west-2
sso_start_url = https://corp.awsapps.com/start

[profile minio]
endpoint_url = http://localhost:9000
region = us-east-1
`

const awsCredentialsFixture = `[default]
aws_access_key_id = AKIAEXAMPLE
aws_secret_access_key = not-copied

[ci]
aws_access_key_id = AKIACI
aws_secret_access_key = also-not-copied
`

func TestReadAWSMakesOneConnectionPerProfile(t *testing.T) {
	home := t.TempDir()
	writeFile(t, home, ".aws/config", awsConfigFixture)
	writeFile(t, home, ".aws/credentials", awsCredentialsFixture)

	entries, _, err := readAWS(home)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"aws-default", "aws-ci", "aws-corp", "aws-minio", "aws-prod"}
	if got := namesOf(entries); !reflect.DeepEqual(got, expected) {
		t.Fatalf("names %v, expected %v", got, expected)
	}
	tests := []struct {
		name, profile, provider, region, endpoint string
	}{
		{"aws-default", "default", domain.ProviderAWS, "us-east-1", ""},
		{"aws-ci", "ci", domain.ProviderAWS, "", ""},
		{"aws-corp", "corp", domain.ProviderAWS, "us-west-2", ""},
		{"aws-minio", "minio", domain.ProviderOther, "us-east-1", "http://localhost:9000"},
		{"aws-prod", "prod", domain.ProviderAWS, "eu-west-1", ""},
	}
	indexed := byName(entries)
	for _, test := range tests {
		entry := indexed[test.name]
		connection := entry.connection
		if connection.Protocol != domain.ProtocolS3 || connection.Authentication != domain.AuthenticationProfile || entry.folder != awsFolder {
			t.Fatalf("%s: %+v", test.name, connection)
		}
		options := connection.S3
		if options.Profile != test.profile || options.Provider != test.provider || options.Region != test.region || options.Endpoint != test.endpoint {
			t.Fatalf("%s: options %+v", test.name, options)
		}
		if len(entry.secrets) != 0 || options.AccessKeyID != "" {
			t.Fatalf("%s: something was copied out of the AWS files", test.name)
		}
	}
}
