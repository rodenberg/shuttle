package sessions

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/connections"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/proxydial"
	"shuttle/src/shared/sshconfiguration"
)

// environmentFor builds what a dialer needs for a session's connection.
func (service *Service) environmentFor(session *live, background bool) remote.Environment {
	values := service.preferences()
	return remote.Environment{
		SessionID:     session.snapshot().ID,
		Secrets:       session.secrets,
		Prompts:       &sessionPrompter{prompter: service.dependencies.Prompts, accepted: session.accepted, sessionID: session.snapshot().ID, background: background},
		Log:           session.log,
		Certificates:  service.dependencies.Certificates,
		Timeout:       values.timeout(),
		KeepAlive:     values.keepAlive(),
		HomeDirectory: service.dependencies.Home,
		ResolveConnection: func(identifier string) (domain.Connection, bool) {
			connection, err := service.dependencies.Connections.Connection(identifier)
			return connection, err == nil
		},
		SecretsFor: func(connectionID string) remote.SecretSource {
			return service.sharedTrustOf(connectionID).secrets
		},
		DialContext: service.proxyDialer(values),
		Interactive: true,
	}
}

// proxySecretName is where the proxy password is kept.
const proxySecretName = "proxy.password"

// proxyDialer returns the dial function of the proxy setting, nil for a
// direct connection or a setting that cannot be used.
func (service *Service) proxyDialer(values Preferences) func(context.Context, string, string) (net.Conn, error) {
	settings := proxydial.Settings{Kind: values.Proxy.Kind, Host: values.Proxy.Host, Port: values.Proxy.Port, User: values.Proxy.User}
	if settings.User != "" && service.dependencies.Secrets != nil {
		settings.Password, _, _ = service.dependencies.Secrets.Get(proxySecretName)
	}
	dial, err := proxydial.New(settings, values.timeout())
	if err != nil || dial == nil {
		return nil
	}
	return dial
}

// SetProxyPassword keeps the proxy password in the Keychain; an empty one
// removes it. It is never sent back to the window.
func (service *Service) SetProxyPassword(password string) error {
	if service.dependencies.Secrets == nil {
		return failures.New(failures.KindNotSupported, "No secret store")
	}
	if password == "" {
		return service.dependencies.Secrets.Delete(proxySecretName)
	}
	return service.dependencies.Secrets.Set(proxySecretName, password)
}

// HasProxyPassword tells whether a proxy password is stored.
func (service *Service) HasProxyPassword() bool {
	if service.dependencies.Secrets == nil {
		return false
	}
	_, found, err := service.dependencies.Secrets.Get(proxySecretName)
	return found && err == nil
}

// connect dials in the background; the session reports its state through
// events.
func (service *Service) connect(session *live, reconnecting bool) {
	session.mutex.Lock()
	if session.stop != nil {
		session.stop()
	}
	ctx, stop := context.WithCancel(context.Background())
	session.stop = stop
	session.generation++
	generation := session.generation
	if reconnecting {
		session.session.State = domain.SessionReconnecting
	} else {
		session.session.State = domain.SessionConnecting
	}
	session.session.FailureMessage = ""
	session.session.FailureKind = ""
	session.mutex.Unlock()
	service.publishSession(session)
	go service.dial(ctx, session, generation, reconnecting)
}

func (service *Service) dial(ctx context.Context, session *live, generation int, reconnecting bool) {
	attempts := 1
	if reconnecting {
		attempts = max(1, service.preferences().ReconnectAttempts)
	}
	var fileSystem remote.FileSystem
	var err error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 || reconnecting {
			delay := reconnectDelays[min(attempt, len(reconnectDelays)-1)]
			session.log.Log(remote.LogInfo, fmt.Sprintf("Reconnecting in %s (attempt %d of %d)", delay, attempt+1, attempts))
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
		session.log.Log(remote.LogInfo, "Connecting to "+session.connection.Address())
		dialContext, cancel := context.WithTimeout(ctx, service.dialDeadline())
		fileSystem, err = service.dependencies.Dialer.Dial(dialContext, session.connection, service.environmentFor(session, reconnecting))
		cancel()
		if err == nil || failures.Permanent(err) || ctx.Err() != nil {
			break
		}
	}
	session.mutex.Lock()
	stale := session.generation != generation
	session.mutex.Unlock()
	if stale || ctx.Err() != nil {
		if fileSystem != nil {
			fileSystem.Close()
		}
		return
	}
	if err != nil {
		service.failed(session, err, reconnecting)
		return
	}
	service.connected(ctx, session, fileSystem)
}

// dialDeadline leaves time for the prompts on top of the network timeout.
func (service *Service) dialDeadline() time.Duration {
	const promptAllowance = 5 * time.Minute
	return service.preferences().timeout() + promptAllowance
}

func (service *Service) connected(ctx context.Context, session *live, fileSystem remote.FileSystem) {
	info := fileSystem.Info()
	session.mutex.Lock()
	session.fileSystem = fileSystem
	state := &session.session
	state.State = domain.SessionConnected
	state.Security = info.Security
	state.SecurityDetail = info.SecurityDetail
	state.Insecure = info.Insecure
	state.HomePath = info.HomePath
	state.Capabilities = fileSystem.Capabilities()
	state.TemporaryCredentials = info.TemporaryCredentials
	if state.ConnectedAt.IsZero() {
		state.ConnectedAt = service.now()
	}
	if state.RemotePath == "" {
		state.RemotePath = firstNonEmpty(session.connection.RemoteStartPath, info.HomePath, "/")
	}
	if state.LocalPath == "" {
		state.LocalPath = service.local.Info().HomePath
	}
	connection := session.connection
	needsHistory := session.historyID == ""
	session.mutex.Unlock()
	session.cache.clear()
	if info.Banner != "" {
		session.log.Log(remote.LogIn, info.Banner)
	}
	session.log.Log(remote.LogInfo, "Connected: "+info.Security)

	if connection.ID != "" && !session.snapshot().Quick {
		service.dependencies.Connections.MarkConnected(connection.ID)
		if info.Insecure && connection.Protocol == domain.ProtocolFTP && connection.FTP != nil && connection.FTP.Encryption != domain.FTPEncryptionNone {
			if err := service.dependencies.Connections.SetPlainFTP(connection.ID); err == nil {
				session.mutex.Lock()
				session.connection.FTP.Encryption = domain.FTPEncryptionNone
				session.mutex.Unlock()
			}
		}
	}
	if needsHistory {
		service.startHistory(session)
	}
	service.publishSession(session)
	go service.keepAlive(ctx, session, fileSystem)
}

func (service *Service) failed(session *live, err error, reconnecting bool) {
	kind := failures.KindOf(err)
	message := failures.MessageOf(err)
	if errors.Is(err, context.DeadlineExceeded) {
		kind, message = failures.KindUnreachable, "The server did not answer in time"
	}
	session.mutex.Lock()
	if reconnecting {
		session.session.State = domain.SessionDisconnected
	} else {
		session.session.State = domain.SessionFailed
	}
	session.session.FailureKind = string(kind)
	session.session.FailureMessage = message
	name := session.session.Name
	identifier := session.session.ID
	session.mutex.Unlock()
	session.log.Log(remote.LogInfo, "Connection failed: "+message)
	service.publishSession(session)
	if reconnecting && service.dependencies.Notifier != nil {
		service.dependencies.Notifier.Notify(domain.NotificationSessionLost, name+" disconnected", message, identifier)
	}
}

// keepAlive pings the server; a failed ping starts a reconnection.
func (service *Service) keepAlive(ctx context.Context, session *live, fileSystem remote.FileSystem) {
	interval := service.preferences().keepAlive()
	pinger, canPing := fileSystem.(remote.Pinger)
	if interval <= 0 || !canPing {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		session.operation.Lock()
		pingContext, cancel := context.WithTimeout(ctx, service.preferences().timeout())
		err := pinger.Ping(pingContext)
		cancel()
		session.operation.Unlock()
		if err != nil && ctx.Err() == nil {
			session.log.Log(remote.LogInfo, "The connection dropped: "+failures.MessageOf(err))
			service.dropAndReconnect(session, fileSystem)
			return
		}
	}
}

// dropAndReconnect replaces a dead connection, once, whoever noticed first.
func (service *Service) dropAndReconnect(session *live, dead remote.FileSystem) {
	session.mutex.Lock()
	if session.fileSystem != dead {
		session.mutex.Unlock()
		return
	}
	session.fileSystem = nil
	session.mutex.Unlock()
	if dead != nil {
		dead.Close()
	}
	service.connect(session, true)
}

func (service *Service) closeConnection(session *live, state domain.SessionState, message string) {
	session.mutex.Lock()
	if session.stop != nil {
		session.stop()
		session.stop = nil
	}
	session.generation++
	fileSystem := session.fileSystem
	session.fileSystem = nil
	session.session.State = state
	session.session.FailureMessage = message
	session.mutex.Unlock()
	if fileSystem != nil {
		session.operation.Lock()
		fileSystem.Close()
		session.operation.Unlock()
		session.log.Log(remote.LogInfo, "Disconnected")
	}
	service.endHistory(session)
	service.publishSession(session)
}

// waitConnected waits for a reconnection started by a dropped operation.
func (service *Service) waitConnected(ctx context.Context, session *live) (remote.FileSystem, error) {
	const pollInterval = 100 * time.Millisecond
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		session.mutex.Lock()
		fileSystem := session.fileSystem
		state := session.session.State
		message := session.session.FailureMessage
		session.mutex.Unlock()
		if fileSystem != nil {
			return fileSystem, nil
		}
		if state == domain.SessionDisconnected || state == domain.SessionFailed {
			return nil, failures.New(failures.KindConnectionLost, firstNonEmpty(message, "Disconnected"))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

// quickConnection turns the quick connect bar into a connection.
func quickConnection(request QuickRequest, resolve func(string) (sshconfiguration.Host, bool)) (domain.Connection, error) {
	if strings.TrimSpace(request.Address) == "" {
		return domain.Connection{}, failures.New(failures.KindInvalidInput, "Type an address to connect to")
	}
	fallback := request.Protocol
	if fallback == "" {
		fallback = domain.ProtocolSFTP
	}
	target := connections.ParseAddress(request.Address, fallback)
	if request.Port > 0 {
		target.Port = request.Port
	}
	if accessKeyID := strings.TrimSpace(request.AccessKeyID); target.Protocol == domain.ProtocolS3 && accessKeyID != "" {
		target.User = accessKeyID
	}
	if target.Provider == domain.ProviderR2 && target.AccountID == "" {
		return domain.Connection{}, failures.New(failures.KindInvalidInput, "Type the Cloudflare account ID: r2://ACCOUNT_ID/bucket, or paste the S3 API URL of the bucket")
	}
	if target.Protocol != domain.ProtocolS3 && target.Host == "" {
		return domain.Connection{}, failures.New(failures.KindInvalidInput, "The address has no host")
	}
	connection := connections.QuickConnection(target)
	if connection.Protocol == domain.ProtocolSFTP && resolve != nil {
		if host, configured := resolve(target.Host); configured {
			connection.SFTP.UseSSHConfiguration = true
			if connection.User == "" {
				connection.User = host.User
			}
		}
	}
	return connection, nil
}

func (service *Service) sshAliasResolver() func(string) (sshconfiguration.Host, bool) {
	return func(alias string) (sshconfiguration.Host, bool) {
		configuration, err := sshconfiguration.Load(service.dependencies.Home)
		if err != nil {
			return sshconfiguration.Host{}, false
		}
		host := configuration.Resolve(alias)
		return host, host.Configured
	}
}
