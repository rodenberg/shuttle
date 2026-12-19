package awsconfiguration

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const testConfig = `# a comment
[default]
region = us-east-1

[profile prod]
aws_access_key_id = AKIAFROMCONFIG
region = eu-west-1
s3 =
    max_concurrent_requests = 20

[profile corp]
sso_session = corp-session
sso_account_id = 123456789012
sso_role_name = Admin

[sso-session corp-session]
sso_start_url = https://corp.awsapps.com/start
sso_region = us-west-2

[profile legacy-sso]
sso_start_url = https://legacy.awsapps.com/start
region = ap-south-1

[profile assumed]
role_arn = arn:aws:iam::123456789012:role/Reader
source_profile = prod

[profile external]
credential_process = /usr/local/bin/creds
endpoint_url = https://minio.local:9000

[profile empty]
output = json
`

const testCredentials = `[default]
aws_access_key_id = AKIADEFAULT
aws_secret_access_key = secret

[only-in-credentials]
aws_access_key_id = AKIAONLY
aws_secret_access_key = secret
`

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func cacheFile(home string, key string) string {
	digest := sha1.Sum([]byte(key))
	return filepath.Join(home, ".aws", "sso", "cache", hex.EncodeToString(digest[:])+".json")
}

func testHome(t *testing.T) string {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".aws", "config"), testConfig)
	writeFile(t, filepath.Join(home, ".aws", "credentials"), testCredentials)
	return home
}

func TestProfiles(t *testing.T) {
	profiles, err := Profiles(testHome(t))
	if err != nil {
		t.Fatal(err)
	}
	expected := []Profile{
		{Name: "default", Kind: KindStatic, Region: "us-east-1"},
		{Name: "assumed", Kind: KindRole},
		{Name: "corp", Kind: KindSSO, Region: "us-west-2"},
		{Name: "empty", Kind: KindUnknown},
		{Name: "external", Kind: KindProcess, Endpoint: "https://minio.local:9000"},
		{Name: "legacy-sso", Kind: KindSSO, Region: "ap-south-1"},
		{Name: "only-in-credentials", Kind: KindStatic},
		{Name: "prod", Kind: KindStatic, Region: "eu-west-1"},
	}
	if len(profiles) != len(expected) {
		t.Fatalf("profiles %+v", profiles)
	}
	for index, want := range expected {
		got := profiles[index]
		if got.Name != want.Name || got.Kind != want.Kind || got.Region != want.Region || got.Endpoint != want.Endpoint {
			t.Errorf("profile %d is %+v, expected %+v", index, got, want)
		}
	}
}

func TestProfilesReadSSOCache(t *testing.T) {
	home := testHome(t)
	writeFile(t, cacheFile(home, "corp-session"), `{"accessToken":"x","expiresAt":"2026-12-19T08:00:00Z"}`)
	writeFile(t, cacheFile(home, "https://legacy.awsapps.com/start"), `{"expiresAt":"2026-12-20T09:30:00UTC"}`)
	profiles, err := Profiles(home)
	if err != nil {
		t.Fatal(err)
	}
	expiries := map[string]time.Time{}
	for _, profile := range profiles {
		expiries[profile.Name] = profile.SSOExpiresAt
	}
	if want := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC); !expiries["corp"].Equal(want) {
		t.Errorf("corp expires %s", expiries["corp"])
	}
	if want := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC); !expiries["legacy-sso"].Equal(want) {
		t.Errorf("legacy-sso expires %s", expiries["legacy-sso"])
	}
	if !expiries["prod"].IsZero() {
		t.Error("a static profile has an SSO expiry")
	}
}

func TestProfilesWithoutFiles(t *testing.T) {
	profiles, err := Profiles(t.TempDir())
	if err != nil || len(profiles) != 0 {
		t.Fatalf("an empty home gave %+v, %v", profiles, err)
	}
}

func TestFilesIgnoreEnvironmentForTemporaryHome(t *testing.T) {
	t.Setenv(configFileVariable, "/elsewhere/config")
	t.Setenv(credentialsFileVariable, "/elsewhere/credentials")
	home := t.TempDir()
	configFile, credentialsFile := Files(home)
	if configFile != filepath.Join(home, ".aws", "config") || credentialsFile != filepath.Join(home, ".aws", "credentials") {
		t.Fatalf("a temporary home used %s and %s", configFile, credentialsFile)
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no user home")
	}
	configFile, credentialsFile = Files(userHome)
	if configFile != "/elsewhere/config" || credentialsFile != "/elsewhere/credentials" {
		t.Fatalf("the real home ignored the variables: %s %s", configFile, credentialsFile)
	}
}

func TestParseSections(t *testing.T) {
	sections := parseSections("key = outside\n; comment\n[one]\nA = 1\n  nested = ignored\nbroken line\n[two]\nb=2 = 3\n")
	if len(sections) != 2 || sections[0].name != "one" || sections[1].name != "two" {
		t.Fatalf("sections %+v", sections)
	}
	if sections[0].values["a"] != "1" || len(sections[0].values) != 1 {
		t.Errorf("one holds %v", sections[0].values)
	}
	if sections[1].values["b"] != "2 = 3" {
		t.Errorf("two holds %v", sections[1].values)
	}
}
