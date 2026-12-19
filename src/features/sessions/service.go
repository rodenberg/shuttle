// Package sessions holds the live connections shown as tabs: it opens them,
// keeps them alive, reconnects them when they drop, lists folders and runs
// the file operations of the panes. The local disk is the session "local".
package sessions

import (
	"context"
	"database/sql"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/local"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/preferences"
	"shuttle/src/shared/secrets"
)

// LocalSessionID names the local disk in every operation of the panes.
const LocalSessionID = "local"

// Delays between reconnection attempts, the last one repeating.
var reconnectDelays = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}

// ConnectionSource is what sessions need of the saved connections,
// implemented by the connections feature and wired in src/app.
type ConnectionSource interface {
	Connection(identifier string) (domain.Connection, error)
	SecretOf(identifier string, name string) (string, bool)
	RememberSecret(identifier string, name string, value string) error
	MarkConnected(identifier string)
	// SetPlainFTP records that the user chose to connect without encryption.
	SetPlainFTP(identifier string) error
}

// Notifier shows a system notification.
type Notifier interface {
	Notify(kind string, title string, body string, sessionID string)
}

// Dependencies are what the service is built from.
type Dependencies struct {
	Database     *sql.DB
	Connections  ConnectionSource
	Dialer       remote.Dialer
	Prompts      remote.Prompter
	Certificates remote.CertificateTrust
	Settings     preferences.Store
	Publisher    eventbus.Publisher
	Notifier     Notifier
	// Home holds .ssh and .aws.
	Home string
	// StagingDirectory holds files downloaded to be opened.
	StagingDirectory string
	// LogsDirectory receives the protocol logs when the user asks.
	LogsDirectory string
	// Secrets holds the proxy password.
	Secrets secrets.Store
}

// Service manages the live sessions.
type Service struct {
	dependencies Dependencies
	tabs         *tabsRepository
	history      *historyRepository
	local        *local.FileSystem
	logFile      *logFile
	now          func() time.Time

	mutex      sync.Mutex
	sessions   map[string]*live
	order      []string
	operations map[string]context.CancelFunc
	// quick keeps the quick connections and the secrets typed for them by
	// session, so background transfers go on after the tab closes.
	quick map[string]*live
	// shared keeps, per saved connection, the secrets typed in prompts and
	// the keys accepted, for every session and transfer of that connection.
	shared map[string]*sharedTrust
}

// sharedTrust is what all sessions of one saved connection share.
type sharedTrust struct {
	secrets  *sessionSecrets
	accepted *acceptedKeys
}

// NewService returns the sessions service.
func NewService(dependencies Dependencies) *Service {
	service := &Service{
		dependencies: dependencies,
		tabs:         &tabsRepository{database: dependencies.Database},
		history:      &historyRepository{database: dependencies.Database},
		local:        local.New(),
		now:          time.Now,
		sessions:     map[string]*live{},
		operations:   map[string]context.CancelFunc{},
		quick:        map[string]*live{},
		shared:       map[string]*sharedTrust{},
	}
	service.logFile = newLogFile(dependencies.LogsDirectory, func() bool { return service.preferences().WriteLogsToFile })
	return service
}

// live is one session and its connection.
type live struct {
	mutex      sync.Mutex
	session    domain.Session
	connection domain.Connection
	fileSystem remote.FileSystem
	secrets    *sessionSecrets
	accepted   *acceptedKeys
	log        *sessionLog
	cache      *listingCache
	stop       context.CancelFunc
	generation int
	historyID  string
	// operation serialises the operations on the browsing connection.
	operation sync.Mutex
}

// snapshotRevision numbers the snapshots of every session.
var snapshotRevision atomic.Int64

func (session *live) snapshot() domain.Session {
	session.mutex.Lock()
	defer session.mutex.Unlock()
	snapshot := session.session
	snapshot.Revision = snapshotRevision.Add(1)
	return snapshot
}

// Preferences returns the settings of sessions and the network.
func (service *Service) Preferences() Preferences {
	return service.preferences()
}

// SetPreferences changes the settings of sessions and the network.
func (service *Service) SetPreferences(values Preferences) error {
	return writePreferences(service.dependencies.Settings, values)
}

func (service *Service) preferences() Preferences {
	if service.dependencies.Settings == nil {
		return readPreferences(preferences.Memory{})
	}
	return readPreferences(service.dependencies.Settings)
}

// Open opens a tab on a saved connection and starts connecting.
func (service *Service) Open(connectionID string) (domain.Session, error) {
	connection, err := service.dependencies.Connections.Connection(connectionID)
	if err != nil {
		return domain.Session{}, err
	}
	session := service.add(connection, true, nil, "", "", false)
	service.connect(session, false)
	return session.snapshot(), nil
}

// QuickRequest is what the quick connect bar sends.
type QuickRequest struct {
	Address  string          `json:"address"`
	Protocol domain.Protocol `json:"protocol"`
	Port     int             `json:"port"`
	// AccessKeyID goes with Secret for S3; without a Secret the secret access
	// key is asked for at connect.
	AccessKeyID string `json:"accessKeyId"`
	Secret      string `json:"secret"`
}

// OpenQuick opens a tab on an address typed in the quick connect bar.
func (service *Service) OpenQuick(request QuickRequest) (domain.Session, error) {
	connection, err := quickConnection(request, service.sshAliasResolver())
	if err != nil {
		return domain.Session{}, err
	}
	typed := map[string]string{}
	if connection.Protocol == domain.ProtocolS3 {
		if request.Secret != "" {
			if connection.S3.AccessKeyID == "" {
				return domain.Session{}, failures.New(failures.KindInvalidInput, "Type the access key ID that goes with the secret access key")
			}
			typed[domain.SecretSecretAccessKey] = request.Secret
		}
	} else if request.Secret != "" {
		typed[domain.SecretPassword] = request.Secret
		if connection.Authentication == domain.AuthenticationAnonymous && connection.User != "" && connection.User != "anonymous" {
			connection.Authentication = domain.AuthenticationPassword
		}
	}
	session := service.add(connection, false, typed, "", "", false)
	service.recordQuickHistory(connection)
	service.connect(session, false)
	return session.snapshot(), nil
}

// Restore creates a disconnected tab from the last launch; it connects when
// selected, through Connect.
func (service *Service) Restore(tab domain.SavedTab) (domain.Session, error) {
	var connection domain.Connection
	saved := tab.ConnectionID != ""
	if saved {
		found, err := service.dependencies.Connections.Connection(tab.ConnectionID)
		if err != nil {
			return domain.Session{}, err
		}
		connection = found
	} else {
		quick, err := quickConnection(QuickRequest{Address: tab.QuickAddress}, service.sshAliasResolver())
		if err != nil {
			return domain.Session{}, err
		}
		connection = quick
	}
	session := service.add(connection, saved, nil, tab.LocalPath, tab.RemotePath, tab.LocalHidden)
	return session.snapshot(), nil
}

// Connect connects a disconnected or failed session.
func (service *Service) Connect(sessionID string) (domain.Session, error) {
	session, err := service.find(sessionID)
	if err != nil {
		return domain.Session{}, err
	}
	state := session.snapshot().State
	if state == domain.SessionDisconnected || state == domain.SessionFailed {
		service.connect(session, false)
	}
	return session.snapshot(), nil
}

// Reconnect drops the connection of a session and opens it again.
func (service *Service) Reconnect(sessionID string) (domain.Session, error) {
	session, err := service.find(sessionID)
	if err != nil {
		return domain.Session{}, err
	}
	service.closeConnection(session, domain.SessionDisconnected, "")
	service.connect(session, false)
	return session.snapshot(), nil
}

// Disconnect closes the connection and keeps the tab.
func (service *Service) Disconnect(sessionID string) error {
	session, err := service.find(sessionID)
	if err != nil {
		return err
	}
	service.closeConnection(session, domain.SessionDisconnected, "")
	return nil
}

// Close closes the connection and the tab.
func (service *Service) Close(sessionID string) error {
	session, err := service.find(sessionID)
	if err != nil {
		return err
	}
	service.closeConnection(session, domain.SessionDisconnected, "")
	service.mutex.Lock()
	delete(service.sessions, sessionID)
	for index, identifier := range service.order {
		if identifier == sessionID {
			service.order = append(service.order[:index], service.order[index+1:]...)
			break
		}
	}
	service.mutex.Unlock()
	service.publish(domain.EventSessionClosed, domain.SessionClosedEvent{SessionID: sessionID})
	return nil
}

// Sessions returns the open tabs in order.
func (service *Service) Sessions() []domain.Session {
	service.mutex.Lock()
	sessions := make([]*live, 0, len(service.order))
	for _, identifier := range service.order {
		sessions = append(sessions, service.sessions[identifier])
	}
	service.mutex.Unlock()
	result := make([]domain.Session, 0, len(sessions))
	for _, session := range sessions {
		result = append(result, session.snapshot())
	}
	return result
}

// Session returns one session.
func (service *Service) Session(sessionID string) (domain.Session, error) {
	session, err := service.find(sessionID)
	if err != nil {
		return domain.Session{}, err
	}
	return session.snapshot(), nil
}

// SetPaths remembers the folders and the local pane state of a tab.
func (service *Service) SetPaths(sessionID string, localPath string, remotePath string, localHidden bool) error {
	session, err := service.find(sessionID)
	if err != nil {
		return err
	}
	session.mutex.Lock()
	session.session.LocalPath = localPath
	session.session.RemotePath = remotePath
	session.session.LocalHidden = localHidden
	session.mutex.Unlock()
	return nil
}

// Reorder sets the order of the tabs.
func (service *Service) Reorder(sessionIDs []string) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	ordered := []string{}
	seen := map[string]bool{}
	for _, identifier := range sessionIDs {
		if _, found := service.sessions[identifier]; found && !seen[identifier] {
			ordered = append(ordered, identifier)
			seen[identifier] = true
		}
	}
	for _, identifier := range service.order {
		if !seen[identifier] {
			ordered = append(ordered, identifier)
		}
	}
	service.order = ordered
}

// Log returns the protocol lines of a session.
func (service *Service) Log(sessionID string) ([]domain.LogLine, error) {
	session, err := service.find(sessionID)
	if err != nil {
		return nil, err
	}
	return session.log.snapshot(), nil
}

// ConnectionSessions returns the sessions open on a connection.
//
//wails:ignore
func (service *Service) ConnectionSessions(connectionID string) []string {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	identifiers := []string{}
	for identifier, session := range service.sessions {
		if session.connection.ID == connectionID {
			identifiers = append(identifiers, identifier)
		}
	}
	sort.Strings(identifiers)
	return identifiers
}

// CloseConnection closes every session of a deleted connection.
//
//wails:ignore
func (service *Service) CloseConnection(connectionID string) {
	for _, identifier := range service.ConnectionSessions(connectionID) {
		_ = service.Close(identifier)
	}
}

// Shutdown closes every connection, recording the end of their history.
//
//wails:ignore
func (service *Service) Shutdown() {
	service.mutex.Lock()
	sessions := make([]*live, 0, len(service.sessions))
	for _, session := range service.sessions {
		sessions = append(sessions, session)
	}
	service.mutex.Unlock()
	for _, session := range sessions {
		service.closeConnection(session, domain.SessionDisconnected, "")
	}
}

func (service *Service) add(connection domain.Connection, saved bool, typed map[string]string, localPath string, remotePath string, localHidden bool) *live {
	identifier := domain.NewIdentifier()
	trust := &sharedTrust{secrets: newSessionSecrets(connection.ID, saved, service.dependencies.Connections, typed), accepted: newAcceptedKeys()}
	if saved {
		trust = service.sharedTrustOf(connection.ID)
	}
	session := &live{
		connection: connection,
		secrets:    trust.secrets,
		accepted:   trust.accepted,
		cache:      newListingCache(),
		session: domain.Session{
			ID:           identifier,
			ConnectionID: connectionIDOf(connection, saved),
			Name:         connection.Name,
			Protocol:     connection.Protocol,
			Color:        connection.Color,
			Address:      connection.Address(),
			State:        domain.SessionDisconnected,
			LocalPath:    firstNonEmpty(localPath, connection.LocalStartPath),
			RemotePath:   remotePath,
			LocalHidden:  localHidden,
			Quick:        !saved,
			Insecure:     connection.Protocol == domain.ProtocolFTP && connection.FTP != nil && connection.FTP.Encryption == domain.FTPEncryptionNone,
		},
	}
	session.log = newSessionLog(identifier, func(event domain.SessionLogEvent) { service.publish(domain.EventSessionLog, event) }, service.logFile)
	service.mutex.Lock()
	service.sessions[identifier] = session
	service.order = append(service.order, identifier)
	if !saved {
		service.quick[identifier] = session
	}
	service.mutex.Unlock()
	return session
}

func (service *Service) sharedTrustOf(connectionID string) *sharedTrust {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	trust, found := service.shared[connectionID]
	if !found {
		trust = &sharedTrust{secrets: newSessionSecrets(connectionID, true, service.dependencies.Connections, nil), accepted: newAcceptedKeys()}
		service.shared[connectionID] = trust
	}
	return trust
}

func connectionIDOf(connection domain.Connection, saved bool) string {
	if saved {
		return connection.ID
	}
	return ""
}

func (service *Service) find(sessionID string) (*live, error) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	session, found := service.sessions[sessionID]
	if !found {
		return nil, failures.New(failures.KindNotFound, "This tab is closed")
	}
	return session, nil
}

func (service *Service) publish(name string, payload any) {
	if service.dependencies.Publisher != nil {
		service.dependencies.Publisher.Publish(name, payload)
	}
}

func (service *Service) publishSession(session *live) {
	service.publish(domain.EventSessionChanged, session.snapshot())
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
