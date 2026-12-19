package importers

import (
	"fmt"
	"path/filepath"

	"shuttle/src/domain"
	"shuttle/src/shared/sshconfiguration"
)

// sshFolder holds the connections imported from ~/.ssh/config.
const sshFolder = "SSH config"

// readOpenSSH turns every Host alias without wildcards into an SFTP
// connection that keeps the alias as its host, so the ssh configuration
// stays the source of truth for name, port, user and keys.
func readOpenSSH(home string) ([]found, string, error) {
	location := filepath.Join(home, ".ssh", "config")
	configuration, err := sshconfiguration.Load(home)
	if err != nil {
		return nil, location, fmt.Errorf("reading %s: %w", location, err)
	}
	entries := []found{}
	for _, alias := range configuration.Hosts() {
		connection := domain.Connection{
			Name:           alias,
			Protocol:       domain.ProtocolSFTP,
			Host:           alias,
			Authentication: domain.AuthenticationAgent,
			SFTP:           &domain.SFTPOptions{UseSSHConfiguration: true},
		}.WithDefaults()
		entries = append(entries, found{folder: sshFolder, connection: connection})
	}
	return entries, location, nil
}
