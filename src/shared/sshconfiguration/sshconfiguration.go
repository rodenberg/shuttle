// Package sshconfiguration reads the OpenSSH client configuration
// (~/.ssh/config, with its Include files) and the known_hosts file, so
// existing setups work unchanged.
package sshconfiguration

import (
	"bytes"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	sshconfig "github.com/kevinburke/ssh_config"
)

const (
	defaultPort = 22
	// maximumIncludeDepth stops Include loops, as OpenSSH does.
	maximumIncludeDepth = 16
	sshDirectoryName    = ".ssh"
	configurationName   = "config"
)

// defaultKeyNames are the keys OpenSSH tries without configuration, in the
// order of the plan.
var defaultKeyNames = []string{"id_ed25519", "id_ecdsa", "id_rsa"}

// Host is what the configuration says about one alias.
type Host struct {
	Alias          string   `json:"alias"`
	HostName       string   `json:"hostName"`
	Port           int      `json:"port"`
	User           string   `json:"user"`
	IdentityFiles  []string `json:"identityFiles"`
	IdentitiesOnly bool     `json:"identitiesOnly"`
	IdentityAgent  string   `json:"identityAgent"`
	ProxyJump      string   `json:"proxyJump"`
	ProxyCommand   string   `json:"proxyCommand"`
	// Configured tells the alias appears in a Host block, so the editor can
	// say "Uses your ssh configuration".
	Configured bool `json:"configured"`
}

// Configuration is a parsed ~/.ssh/config.
type Configuration struct {
	home    string
	parsed  *sshconfig.Config
	aliases []string
}

// Load reads home/.ssh/config. A missing file gives an empty configuration.
func Load(home string) (*Configuration, error) {
	configuration := &Configuration{home: home}
	content, err := readWithIncludes(home, filepath.Join(home, sshDirectoryName, configurationName), 0)
	if err != nil {
		if os.IsNotExist(err) {
			return configuration, nil
		}
		return configuration, fmt.Errorf("reading the ssh configuration: %w", err)
	}
	parsed, err := sshconfig.DecodeBytes(content)
	if err != nil {
		return configuration, fmt.Errorf("parsing the ssh configuration: %w", err)
	}
	configuration.parsed = parsed
	configuration.aliases = aliasesOf(parsed)
	return configuration, nil
}

// readWithIncludes returns the file with every Include directive replaced
// by the content of the files it names. The parser resolves relative
// includes against the real home folder, so this does it against home.
func readWithIncludes(home string, path string, depth int) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if depth >= maximumIncludeDepth {
		return nil, fmt.Errorf("too many nested Include directives in %s", path)
	}
	var output bytes.Buffer
	for _, line := range strings.Split(string(content), "\n") {
		keyword, arguments := splitDirective(line)
		if !strings.EqualFold(keyword, "include") {
			output.WriteString(line)
			output.WriteByte('\n')
			continue
		}
		for _, pattern := range strings.Fields(arguments) {
			matches, _ := filepath.Glob(includePath(home, pattern))
			for _, match := range matches {
				included, err := readWithIncludes(home, match, depth+1)
				if err != nil && !os.IsNotExist(err) {
					return nil, err
				}
				output.Write(included)
				output.WriteByte('\n')
			}
		}
	}
	return output.Bytes(), nil
}

// splitDirective splits "Keyword value" or "Keyword=value".
func splitDirective(line string) (string, string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", ""
	}
	index := strings.IndexAny(trimmed, " \t=")
	if index < 0 {
		return trimmed, ""
	}
	arguments := strings.TrimLeft(trimmed[index:], " \t=")
	return trimmed[:index], strings.TrimSpace(arguments)
}

func includePath(home string, pattern string) string {
	pattern = strings.Trim(pattern, `"`)
	switch {
	case filepath.IsAbs(pattern):
		return pattern
	case strings.HasPrefix(pattern, "~/"):
		return filepath.Join(home, pattern[2:])
	default:
		return filepath.Join(home, sshDirectoryName, pattern)
	}
}

// aliasesOf lists the patterns of Host blocks without wildcards or
// negation, in file order, once each.
func aliasesOf(parsed *sshconfig.Config) []string {
	seen := map[string]bool{}
	aliases := []string{}
	for _, host := range parsed.Hosts {
		keyword, _ := splitDirective(strings.SplitN(host.String(), "\n", 2)[0])
		if !strings.EqualFold(keyword, "host") {
			continue
		}
		for _, pattern := range host.Patterns {
			text := pattern.String()
			if strings.ContainsAny(text, "*?!") || seen[text] {
				continue
			}
			seen[text] = true
			aliases = append(aliases, text)
		}
	}
	return aliases
}

// Hosts returns the aliases of the Host blocks without wildcards, in file
// order.
func (configuration *Configuration) Hosts() []string {
	return append([]string{}, configuration.aliases...)
}

// Resolve returns what applies to an alias or host name, with ~ expanded in
// paths and the defaults of OpenSSH (port 22) filled in.
func (configuration *Configuration) Resolve(alias string) Host {
	host := Host{Alias: alias, HostName: alias, Port: defaultPort}
	for _, known := range configuration.aliases {
		if known == alias {
			host.Configured = true
		}
	}
	if configuration.parsed == nil {
		return host
	}
	host.HostName = configuration.value(alias, "HostName", alias)
	host.HostName = expandTokens(host.HostName, tokens{alias: alias, hostName: alias, home: configuration.home})
	if port, err := strconv.Atoi(configuration.value(alias, "Port", "")); err == nil && port > 0 {
		host.Port = port
	}
	host.User = configuration.value(alias, "User", "")
	values := tokens{alias: alias, hostName: host.HostName, user: host.User, port: host.Port, home: configuration.home}
	identityFiles, _ := configuration.parsed.GetAll(alias, "IdentityFile")
	for _, file := range identityFiles {
		if strings.EqualFold(file, "none") {
			continue
		}
		host.IdentityFiles = append(host.IdentityFiles, expandPath(expandTokens(file, values), configuration.home))
	}
	host.IdentitiesOnly = strings.EqualFold(configuration.value(alias, "IdentitiesOnly", ""), "yes")
	if agent := configuration.value(alias, "IdentityAgent", ""); agent != "" && !strings.EqualFold(agent, "none") {
		host.IdentityAgent = expandPath(expandTokens(strings.Trim(agent, `"`), values), configuration.home)
	}
	if jump := configuration.value(alias, "ProxyJump", ""); !strings.EqualFold(jump, "none") {
		host.ProxyJump = jump
	}
	if command := configuration.value(alias, "ProxyCommand", ""); !strings.EqualFold(command, "none") {
		host.ProxyCommand = command
	}
	return host
}

func (configuration *Configuration) value(alias string, key string, fallback string) string {
	value, err := configuration.parsed.Get(alias, key)
	if err != nil || value == "" {
		return fallback
	}
	return value
}

// tokens are the values of the % tokens of ssh_config.
type tokens struct {
	alias    string
	hostName string
	user     string
	port     int
	home     string
}

// expandTokens replaces %h, %n, %r, %u, %p, %d and %%.
func expandTokens(text string, values tokens) string {
	if !strings.Contains(text, "%") {
		return text
	}
	localUser := ""
	if current, err := user.Current(); err == nil {
		localUser = current.Username
	}
	remoteUser := values.user
	if remoteUser == "" {
		remoteUser = localUser
	}
	port := ""
	if values.port > 0 {
		port = strconv.Itoa(values.port)
	}
	replacer := strings.NewReplacer(
		"%%", "%", "%h", values.hostName, "%n", values.alias, "%r", remoteUser,
		"%u", localUser, "%p", port, "%d", values.home,
	)
	return replacer.Replace(text)
}

// expandPath expands a leading ~ to the home folder.
func expandPath(path string, home string) string {
	path = strings.Trim(path, `"`)
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}

// ExpandPath expands a leading ~ of a path to the home folder, for key
// files typed in the editor.
func ExpandPath(path string, home string) string {
	return expandPath(path, home)
}

// DefaultIdentityFiles are the keys OpenSSH tries without configuration,
// that exist under home/.ssh.
func DefaultIdentityFiles(home string) []string {
	files := []string{}
	for _, name := range defaultKeyNames {
		path := filepath.Join(home, sshDirectoryName, name)
		if information, err := os.Stat(path); err == nil && !information.IsDir() {
			files = append(files, path)
		}
	}
	return files
}

// KnownHostsFile is the known_hosts file of the user.
func KnownHostsFile(home string) string {
	return filepath.Join(home, sshDirectoryName, "known_hosts")
}
