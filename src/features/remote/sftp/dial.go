// Package sftp connects to SFTP servers over SSH and puts them behind the
// remote FileSystem interface. It reads the OpenSSH configuration, the
// known_hosts file and the ssh-agent, so existing setups work unchanged.
package sftp

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/sshconfiguration"
)

const (
	defaultTimeout = 30 * time.Second
	// maximumConcurrentRequests keeps many requests in flight per file, the
	// main lever on throughput over a high latency link.
	maximumConcurrentRequests = 64
	posixRenameExtension      = "posix-rename@openssh.com"
	statVFSExtension          = "statvfs@openssh.com"
)

// target is where a connection goes, after the ssh configuration applied.
type target struct {
	alias          string
	hostName       string
	port           int
	user           string
	identityFiles  []string
	identitiesOnly bool
	identityAgent  string
	proxyJump      string
	proxyCommand   string
}

func (destination target) address() string {
	return net.JoinHostPort(destination.hostName, strconv.Itoa(destination.port))
}

// dialer holds the state of one connection attempt: the answers given in
// prompts, the failure a callback reported and how the host key checked.
type dialer struct {
	ctx           context.Context
	connection    domain.Connection
	environment   remote.Environment
	home          string
	configuration *sshconfiguration.Configuration
	knownHosts    *sshconfiguration.KnownHosts
	timeout       time.Duration
	guard         *deadlineGuard
	// isJump marks the dialer of a jump host, which never jumps again.
	isJump bool

	failure      error
	hostKey      ssh.PublicKey
	hostKeyState string
	banner       string
	pending      []pendingSecret
	closers      []func()
}

// pendingSecret is a secret typed in a prompt, kept once the sign-in works.
type pendingSecret struct {
	name    string
	value   string
	persist bool
}

// Host key states shown in the security chip.
const (
	hostKeyVerified = "verified"
	hostKeyTrusted  = "trusted"
	hostKeyNotSaved = "not saved"
)

// Dial connects to the SFTP server of a connection.
func Dial(ctx context.Context, connection domain.Connection, environment remote.Environment) (remote.FileSystem, error) {
	connection = connection.WithDefaults()
	connectionDialer, err := newDialer(ctx, connection, environment)
	if err != nil {
		return nil, err
	}
	defer connectionDialer.closeHelpers()
	destination := connectionDialer.resolve(connection)
	if strings.TrimSpace(destination.hostName) == "" {
		return nil, failures.New(failures.KindInvalidInput, "The host is empty")
	}

	sshClient, jumpClient, err := connectionDialer.connect(destination)
	if err != nil {
		return nil, err
	}
	fileSystem, err := connectionDialer.openFileSystem(sshClient, jumpClient, destination)
	if err != nil {
		sshClient.Close()
		if jumpClient != nil {
			jumpClient.Close()
		}
		return nil, err
	}
	return fileSystem, nil
}

func newDialer(ctx context.Context, connection domain.Connection, environment remote.Environment) (*dialer, error) {
	home := environment.HomeDirectory
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("locating the home folder: %w", err)
		}
		home = userHome
	}
	configuration, err := sshconfiguration.Load(home)
	if err != nil {
		logLine(environment, remote.LogInfo, "The ssh configuration could not be read: "+err.Error())
	}
	timeout := environment.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &dialer{
		ctx:           ctx,
		connection:    connection,
		environment:   environment,
		home:          home,
		configuration: configuration,
		knownHosts:    sshconfiguration.OpenKnownHosts(sshconfiguration.KnownHostsFile(home)),
		timeout:       timeout,
	}, nil
}

// resolve applies the ssh configuration to a connection; what the
// connection says wins over the configuration.
func (connectionDialer *dialer) resolve(connection domain.Connection) target {
	alias := strings.TrimSpace(connection.Host)
	host := sshconfiguration.Host{Alias: alias, HostName: alias, Port: domain.DefaultSFTPPort}
	if connection.SFTP == nil || connection.SFTP.UseSSHConfiguration {
		host = connectionDialer.configuration.Resolve(alias)
	}
	destination := target{
		alias: alias, hostName: host.HostName, port: host.Port, user: host.User,
		identityFiles: host.IdentityFiles, identitiesOnly: host.IdentitiesOnly, identityAgent: host.IdentityAgent,
		proxyJump: host.ProxyJump, proxyCommand: host.ProxyCommand,
	}
	if connection.Port > 0 {
		destination.port = connection.Port
	}
	if destination.port <= 0 {
		destination.port = domain.DefaultSFTPPort
	}
	if strings.TrimSpace(connection.User) != "" {
		destination.user = strings.TrimSpace(connection.User)
	}
	if destination.user == "" {
		destination.user = localUserName()
	}
	return destination
}

func localUserName() string {
	if current, err := user.Current(); err == nil {
		return current.Username
	}
	return os.Getenv("USER")
}

// connect opens the SSH connection, through the jump host when there is one.
func (connectionDialer *dialer) connect(destination target) (*ssh.Client, *ssh.Client, error) {
	jump, err := connectionDialer.jumpConnection(destination)
	if err != nil {
		return nil, nil, err
	}
	if jump == nil && destination.proxyCommand != "" {
		return nil, nil, failures.New(failures.KindNotSupported, "This host needs ProxyCommand, which shuttle does not support yet")
	}

	var transport net.Conn
	var jumpClient *ssh.Client
	if jump != nil {
		jumpClient, err = connectionDialer.dialJump(*jump)
		if err != nil {
			return nil, nil, err
		}
		connectionDialer.log(remote.LogInfo, "Connecting to "+destination.address()+" through the jump host")
		transport, err = jumpClient.Dial("tcp", destination.address())
		if err != nil {
			jumpClient.Close()
			return nil, nil, unreachable(destination, err)
		}
	} else {
		connectionDialer.log(remote.LogInfo, "Connecting to "+destination.address())
		transport, err = connectionDialer.environment.DialNetwork(connectionDialer.ctx, "tcp", destination.address(), connectionDialer.timeout)
		if err != nil {
			if connectionDialer.ctx.Err() != nil {
				return nil, nil, failures.Wrap(failures.KindCanceled, "The connection was canceled", err)
			}
			return nil, nil, unreachable(destination, err)
		}
	}

	sshClient, err := connectionDialer.handshake(transport, destination)
	if err != nil {
		if jumpClient != nil {
			jumpClient.Close()
		}
		return nil, nil, err
	}
	return sshClient, jumpClient, nil
}

// handshake runs the SSH handshake and the sign-in on an open transport.
func (connectionDialer *dialer) handshake(transport net.Conn, destination target) (*ssh.Client, error) {
	connectionDialer.guard = newDeadlineGuard(transport, connectionDialer.timeout)
	stopWatching := context.AfterFunc(connectionDialer.ctx, func() { transport.Close() })
	defer stopWatching()

	configuration := &ssh.ClientConfig{
		User:            destination.user,
		Auth:            connectionDialer.authenticationMethods(destination),
		HostKeyCallback: connectionDialer.hostKeyCallback(destination),
		BannerCallback: func(message string) error {
			connectionDialer.banner = strings.TrimSpace(message)
			connectionDialer.log(remote.LogIn, connectionDialer.banner)
			return nil
		},
		Timeout: connectionDialer.timeout,
	}
	connection, channels, requests, err := ssh.NewClientConn(transport, destination.address(), configuration)
	connectionDialer.guard.clear()
	if err != nil {
		transport.Close()
		return nil, connectionDialer.handshakeFailure(err, destination)
	}
	connectionDialer.log(remote.LogIn, "Signed in as "+destination.user+" ("+string(connection.ServerVersion())+")")
	connectionDialer.keepPendingSecrets()
	return ssh.NewClient(connection, channels, requests), nil
}

// keepPendingSecrets stores the secrets typed in prompts, now that they
// worked.
func (connectionDialer *dialer) keepPendingSecrets() {
	if connectionDialer.environment.Secrets == nil {
		return
	}
	for _, secret := range connectionDialer.pending {
		connectionDialer.environment.Secrets.Remember(secret.name, secret.value, secret.persist)
	}
	connectionDialer.pending = nil
}

// openFileSystem starts the SFTP subsystem on a signed in connection.
func (connectionDialer *dialer) openFileSystem(sshClient *ssh.Client, jumpClient *ssh.Client, destination target) (remote.FileSystem, error) {
	client, err := sftp.NewClient(sshClient,
		sftp.UseConcurrentReads(true),
		sftp.UseConcurrentWrites(true),
		sftp.MaxConcurrentRequestsPerFile(maximumConcurrentRequests),
	)
	if err != nil {
		return nil, failures.Wrap(failures.KindNotSupported, "The server does not offer SFTP", err)
	}
	home, err := client.Getwd()
	if err != nil || home == "" {
		home = "/"
	}
	_, posixRename := client.HasExtension(posixRenameExtension)
	_, statVFS := client.HasExtension(statVFSExtension)
	connectionDialer.log(remote.LogInfo, "SFTP ready, home folder "+home)
	return &fileSystem{
		client:      client,
		sshClient:   sshClient,
		jumpClient:  jumpClient,
		posixRename: posixRename,
		statVFS:     statVFS,
		logger:      connectionDialer.environment.Log,
		info:        connectionDialer.info(sshClient, destination, home),
	}, nil
}

func (connectionDialer *dialer) info(sshClient *ssh.Client, destination target, home string) remote.Info {
	keyType := "ssh"
	detail := ""
	if connectionDialer.hostKey != nil {
		keyType = connectionDialer.hostKey.Type()
		detail = "Host key " + keyType + " " + sshconfiguration.FingerprintSHA256(connectionDialer.hostKey)
	}
	if version := string(sshClient.ServerVersion()); version != "" {
		if detail != "" {
			detail += " · "
		}
		detail += "server " + version
	}
	return remote.Info{
		Security:       keyType + " · " + connectionDialer.hostKeyState,
		SecurityDetail: detail,
		HomePath:       home,
		Banner:         connectionDialer.banner,
		User:           destination.user,
	}
}

func (connectionDialer *dialer) closeHelpers() {
	for _, closer := range connectionDialer.closers {
		closer()
	}
	connectionDialer.closers = nil
}

func (connectionDialer *dialer) log(direction string, text string) {
	logLine(connectionDialer.environment, direction, text)
}

func logLine(environment remote.Environment, direction string, text string) {
	if environment.Log != nil && text != "" {
		environment.Log.Log(direction, text)
	}
}

// deadlineGuard bounds each network step of the handshake, but not the
// time the user takes to answer a prompt.
type deadlineGuard struct {
	transport net.Conn
	timeout   time.Duration
}

func newDeadlineGuard(transport net.Conn, timeout time.Duration) *deadlineGuard {
	guard := &deadlineGuard{transport: transport, timeout: timeout}
	guard.resume()
	return guard
}

func (guard *deadlineGuard) pause() {
	if guard != nil {
		_ = guard.transport.SetDeadline(time.Time{})
	}
}

func (guard *deadlineGuard) resume() {
	if guard != nil {
		_ = guard.transport.SetDeadline(time.Now().Add(guard.timeout))
	}
}

func (guard *deadlineGuard) clear() {
	guard.pause()
}
