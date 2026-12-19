package sftp

import (
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// jumpConnection returns the one jump host of a connection: the saved
// connection it names, or the first hop of ProxyJump. Nil when there is
// none.
func (connectionDialer *dialer) jumpConnection(destination target) (*domain.Connection, error) {
	if connectionDialer.isJump {
		return nil, nil
	}
	if options := connectionDialer.connection.SFTP; options != nil && options.JumpConnectionID != "" {
		if connectionDialer.environment.ResolveConnection == nil {
			return nil, failures.New(failures.KindNotFound, "The jump host connection cannot be found")
		}
		jump, found := connectionDialer.environment.ResolveConnection(options.JumpConnectionID)
		if !found {
			return nil, failures.New(failures.KindNotFound, "The jump host connection was deleted")
		}
		if jump.Protocol != domain.ProtocolSFTP {
			return nil, failures.New(failures.KindInvalidInput, "The jump host must be an SFTP connection")
		}
		return &jump, nil
	}
	if destination.proxyJump == "" {
		return nil, nil
	}
	hop := strings.TrimSpace(strings.Split(destination.proxyJump, ",")[0])
	hop = strings.TrimPrefix(hop, "ssh://")
	jump := domain.Connection{
		Protocol:       domain.ProtocolSFTP,
		Name:           hop,
		Authentication: domain.AuthenticationAgent,
		SFTP:           &domain.SFTPOptions{UseSSHConfiguration: true},
	}
	if at := strings.LastIndex(hop, "@"); at >= 0 {
		jump.User = hop[:at]
		hop = hop[at+1:]
	}
	jump.Host = hop
	if colon := strings.LastIndex(hop, ":"); colon >= 0 && !strings.HasSuffix(hop, "]") {
		if port, err := strconv.Atoi(hop[colon+1:]); err == nil {
			jump.Host = hop[:colon]
			jump.Port = port
		}
	}
	jump.Host = strings.Trim(jump.Host, "[]")
	return &jump, nil
}

// dialJump signs in to the jump host with its own saved secrets when it is
// a saved connection; otherwise with the agent, keys and prompts only.
func (connectionDialer *dialer) dialJump(jump domain.Connection) (*ssh.Client, error) {
	jump = jump.WithDefaults()
	environment := connectionDialer.environment
	environment.Secrets = remote.MemorySecrets{}
	if jump.ID != "" && connectionDialer.environment.SecretsFor != nil {
		if secrets := connectionDialer.environment.SecretsFor(jump.ID); secrets != nil {
			environment.Secrets = secrets
		}
	}
	jumpDialer := &dialer{
		ctx:           connectionDialer.ctx,
		connection:    jump,
		environment:   environment,
		home:          connectionDialer.home,
		configuration: connectionDialer.configuration,
		knownHosts:    connectionDialer.knownHosts,
		timeout:       connectionDialer.timeout,
		isJump:        true,
	}
	defer jumpDialer.closeHelpers()
	destination := jumpDialer.resolve(jump)
	connectionDialer.log(remote.LogInfo, "Connecting to the jump host "+destination.address())
	client, _, err := jumpDialer.connect(destination)
	if err != nil {
		return nil, err
	}
	return client, nil
}
