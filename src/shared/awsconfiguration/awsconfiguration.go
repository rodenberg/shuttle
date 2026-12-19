// Package awsconfiguration reads the profiles of ~/.aws/config and
// ~/.aws/credentials, without copying anything out of them.
package awsconfiguration

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Profile kinds.
const (
	KindStatic  = "static"
	KindSSO     = "sso"
	KindRole    = "role"
	KindProcess = "process"
	KindUnknown = "unknown"
)

// DefaultProfile is the profile used when none is named.
const DefaultProfile = "default"

// Environment variables that move the files, honored for the real home only.
const (
	configFileVariable      = "AWS_CONFIG_FILE"
	credentialsFileVariable = "AWS_SHARED_CREDENTIALS_FILE"
)

const (
	profilePrefix    = "profile "
	ssoSessionPrefix = "sso-session "
)

// Profile is one named profile.
type Profile struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Region string `json:"region"`
	// SSOExpiresAt is when the cached SSO sign-in ends, zero when unknown.
	SSOExpiresAt time.Time `json:"ssoExpiresAt"`
	// Endpoint is the endpoint_url of the profile, if any.
	Endpoint string `json:"endpoint"`
}

// Files returns the config and credentials files used for a home folder.
// The environment variables of the AWS CLI apply only to the real home of
// the user, so tests with a temporary home are not affected.
func Files(home string) (configFile string, credentialsFile string) {
	configFile = filepath.Join(home, ".aws", "config")
	credentialsFile = filepath.Join(home, ".aws", "credentials")
	userHome, err := os.UserHomeDir()
	if err != nil || filepath.Clean(userHome) != filepath.Clean(home) {
		return configFile, credentialsFile
	}
	if value := os.Getenv(configFileVariable); value != "" {
		configFile = value
	}
	if value := os.Getenv(credentialsFileVariable); value != "" {
		credentialsFile = value
	}
	return configFile, credentialsFile
}

// Profiles returns the profiles of home/.aws/config and
// home/.aws/credentials, merged by name and sorted, "default" first.
func Profiles(home string) ([]Profile, error) {
	configFile, credentialsFile := Files(home)
	configSections, err := readSectionsIfPresent(configFile)
	if err != nil {
		return nil, err
	}
	credentialSections, err := readSectionsIfPresent(credentialsFile)
	if err != nil {
		return nil, err
	}

	ssoSessions := map[string]map[string]string{}
	values := map[string]map[string]string{}
	merge := func(name string, keys map[string]string) {
		if values[name] == nil {
			values[name] = map[string]string{}
		}
		for key, value := range keys {
			values[name][key] = value
		}
	}
	for _, section := range configSections {
		switch {
		case strings.HasPrefix(section.name, ssoSessionPrefix):
			ssoSessions[strings.TrimSpace(strings.TrimPrefix(section.name, ssoSessionPrefix))] = section.values
		case strings.HasPrefix(section.name, profilePrefix):
			merge(strings.TrimSpace(strings.TrimPrefix(section.name, profilePrefix)), section.values)
		case section.name == DefaultProfile:
			merge(DefaultProfile, section.values)
		}
	}
	for _, section := range credentialSections {
		merge(section.name, section.values)
	}

	profiles := make([]Profile, 0, len(values))
	for name, keys := range values {
		profile := Profile{Name: name, Kind: kindOf(keys), Region: keys["region"], Endpoint: keys["endpoint_url"]}
		if profile.Kind == KindSSO {
			profile.SSOExpiresAt = ssoExpiry(home, keys)
			if profile.Region == "" {
				if session, found := ssoSessions[keys["sso_session"]]; found {
					profile.Region = session["sso_region"]
				}
			}
		}
		profiles = append(profiles, profile)
	}
	sort.Slice(profiles, func(first, second int) bool {
		if (profiles[first].Name == DefaultProfile) != (profiles[second].Name == DefaultProfile) {
			return profiles[first].Name == DefaultProfile
		}
		return profiles[first].Name < profiles[second].Name
	})
	return profiles, nil
}

func kindOf(keys map[string]string) string {
	switch {
	case keys["aws_access_key_id"] != "":
		return KindStatic
	case keys["sso_session"] != "" || keys["sso_start_url"] != "":
		return KindSSO
	case keys["role_arn"] != "":
		return KindRole
	case keys["credential_process"] != "":
		return KindProcess
	}
	return KindUnknown
}

// ssoExpiry reads the expiry of the cached SSO token: the cache file is
// named after the SHA-1 of the session name, or of the start URL for the
// legacy configuration.
func ssoExpiry(home string, keys map[string]string) time.Time {
	cacheKey := keys["sso_session"]
	if cacheKey == "" {
		cacheKey = keys["sso_start_url"]
	}
	if cacheKey == "" {
		return time.Time{}
	}
	digest := sha1.Sum([]byte(cacheKey))
	content, err := os.ReadFile(filepath.Join(home, ".aws", "sso", "cache", hex.EncodeToString(digest[:])+".json"))
	if err != nil {
		return time.Time{}
	}
	var cached struct {
		ExpiresAt string `json:"expiresAt"`
	}
	if json.Unmarshal(content, &cached) != nil {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05UTC", "2006-01-02T15:04:05Z0700"} {
		if parsed, err := time.Parse(layout, cached.ExpiresAt); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

type section struct {
	name   string
	values map[string]string
}

func readSectionsIfPresent(path string) ([]section, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return parseSections(string(content)), nil
}

// parseSections reads an INI file as the AWS CLI writes it. Indented lines
// continue a nested value (such as s3 =) and are ignored.
func parseSections(content string) []section {
	sections := []section{}
	var current *section
	for _, rawLine := range strings.Split(content, "\n") {
		if strings.HasPrefix(rawLine, " ") || strings.HasPrefix(rawLine, "\t") {
			continue
		}
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sections = append(sections, section{name: strings.TrimSpace(line[1 : len(line)-1]), values: map[string]string{}})
			current = &sections[len(sections)-1]
			continue
		}
		if current == nil {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		current.values[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}
	return sections
}
