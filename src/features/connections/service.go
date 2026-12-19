package connections

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/awsconfiguration"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/secrets"
	"shuttle/src/shared/sshconfiguration"
)

// exportVersion is the version of the export file format.
const exportVersion = 1

// testTimeout bounds a connection test.
const testTimeout = 45 * time.Second

// Secrets are the secrets typed in the editor. An empty value keeps the
// stored one; Clear removes them all first.
type Secrets struct {
	Password        string `json:"password"`
	Passphrase      string `json:"passphrase"`
	SecretAccessKey string `json:"secretAccessKey"`
	SessionToken    string `json:"sessionToken"`
	Clear           bool   `json:"clear"`
}

func (typed Secrets) values() map[string]string {
	return map[string]string{
		domain.SecretPassword:        typed.Password,
		domain.SecretPassphrase:      typed.Passphrase,
		domain.SecretSecretAccessKey: typed.SecretAccessKey,
		domain.SecretSessionToken:    typed.SessionToken,
	}
}

// TestCheck is one thing a connection test checked.
type TestCheck struct {
	Label  string `json:"label"`
	Status string `json:"status"` // passed | warning | failed
	Detail string `json:"detail"`
}

// TestResult is what a connection test found.
type TestResult struct {
	Level                string      `json:"level"` // success | warning | error
	Summary              string      `json:"summary"`
	Checks               []TestCheck `json:"checks"`
	DurationMilliseconds int64       `json:"durationMilliseconds"`
}

// Tester opens a connection to test it, implemented by the sessions feature
// and wired in src/app.
type Tester interface {
	Test(ctx context.Context, connection domain.Connection, typed map[string]string) TestResult
}

// DeletionListener hears that a connection is gone, to cancel its transfers
// and close its sessions.
type DeletionListener interface {
	ConnectionDeleted(identifier string)
}

// Service lets the frontend manage the saved connections.
type Service struct {
	repository   *Repository
	certificates *Certificates
	secrets      secrets.Store
	publisher    eventbus.Publisher
	home         string
	tester       Tester
	listener     DeletionListener
	now          func() time.Time
}

// NewService returns the connections service. home holds .ssh and .aws.
func NewService(repository *Repository, certificates *Certificates, store secrets.Store, publisher eventbus.Publisher, home string) *Service {
	return &Service{repository: repository, certificates: certificates, secrets: store, publisher: publisher, home: home, now: time.Now}
}

// UseTester sets what tests connections.
//
//wails:ignore
func (service *Service) UseTester(tester Tester) { service.tester = tester }

// UseDeletionListener sets what hears deletions.
//
//wails:ignore
func (service *Service) UseDeletionListener(listener DeletionListener) { service.listener = listener }

// Connections returns every saved connection, with HasSecret set.
func (service *Service) Connections() ([]domain.Connection, error) {
	list, err := service.repository.List()
	if err != nil {
		return nil, err
	}
	for index := range list {
		list[index].HasSecret = service.hasSecret(list[index])
	}
	return list, nil
}

// Connection returns one saved connection.
func (service *Service) Connection(identifier string) (domain.Connection, error) {
	connection, err := service.repository.Get(identifier)
	if err != nil {
		return domain.Connection{}, err
	}
	connection.HasSecret = service.hasSecret(connection)
	return connection, nil
}

// Folders returns the folders.
func (service *Service) Folders() ([]domain.Folder, error) {
	return service.repository.Folders()
}

// SaveConnection creates or updates a connection and its secrets.
func (service *Service) SaveConnection(connection domain.Connection, typed Secrets) (domain.Connection, error) {
	connection = connection.WithDefaults()
	connection.Name = strings.TrimSpace(connection.Name)
	if err := connection.Validate(); err != nil {
		return domain.Connection{}, err
	}
	now := service.now()
	if connection.ID == "" {
		connection.ID = domain.NewIdentifier()
		connection.CreatedAt = now
		position, err := service.repository.NextPosition(connection.FolderID)
		if err != nil {
			return domain.Connection{}, err
		}
		connection.Position = position
	} else if existing, err := service.repository.Get(connection.ID); err == nil {
		connection.CreatedAt = existing.CreatedAt
		connection.LastConnectedAt = existing.LastConnectedAt
		if existing.FolderID != connection.FolderID {
			position, err := service.repository.NextPosition(connection.FolderID)
			if err != nil {
				return domain.Connection{}, err
			}
			connection.Position = position
		}
	} else {
		connection.CreatedAt = now
	}
	connection.UpdatedAt = now
	if err := service.repository.Save(connection); err != nil {
		return domain.Connection{}, err
	}
	if err := service.storeSecrets(connection.ID, typed); err != nil {
		return domain.Connection{}, err
	}
	service.changed()
	return service.Connection(connection.ID)
}

func (service *Service) storeSecrets(identifier string, typed Secrets) error {
	if typed.Clear {
		service.deleteSecrets(identifier)
	}
	for name, value := range typed.values() {
		if value == "" {
			continue
		}
		if err := service.secrets.Set(domain.SecretName(identifier, name), value); err != nil {
			return fmt.Errorf("keeping the secret in the Keychain: %w", err)
		}
	}
	return nil
}

// ImportConnection saves a new connection with its secrets, for the
// importers.
//
//wails:ignore
func (service *Service) ImportConnection(connection domain.Connection, values map[string]string) (domain.Connection, error) {
	connection.ID = ""
	typed := Secrets{
		Password:        values[domain.SecretPassword],
		Passphrase:      values[domain.SecretPassphrase],
		SecretAccessKey: values[domain.SecretSecretAccessKey],
		SessionToken:    values[domain.SecretSessionToken],
	}
	return service.SaveConnection(connection, typed)
}

// EnsureFolder returns the folder of that name, creating it when missing.
//
//wails:ignore
func (service *Service) EnsureFolder(name string) (domain.Folder, error) {
	folders, err := service.repository.Folders()
	if err != nil {
		return domain.Folder{}, err
	}
	for _, folder := range folders {
		if strings.EqualFold(folder.Name, strings.TrimSpace(name)) {
			return folder, nil
		}
	}
	return service.SaveFolder(domain.Folder{Name: name})
}

// DeleteConnection removes a connection, its secrets, bookmarks and
// history. Its queued transfers are canceled.
func (service *Service) DeleteConnection(identifier string) error {
	if _, err := service.repository.Get(identifier); err != nil {
		return err
	}
	if service.listener != nil {
		service.listener.ConnectionDeleted(identifier)
	}
	if err := service.repository.Delete(identifier); err != nil {
		return err
	}
	service.deleteSecrets(identifier)
	service.changed()
	return nil
}

func (service *Service) deleteSecrets(identifier string) {
	for _, name := range []string{domain.SecretPassword, domain.SecretPassphrase, domain.SecretSecretAccessKey, domain.SecretSessionToken} {
		_ = service.secrets.Delete(domain.SecretName(identifier, name))
	}
}

// DuplicateConnection copies a connection and its secrets under a new name.
func (service *Service) DuplicateConnection(identifier string) (domain.Connection, error) {
	original, err := service.repository.Get(identifier)
	if err != nil {
		return domain.Connection{}, err
	}
	names, err := service.names()
	if err != nil {
		return domain.Connection{}, err
	}
	copied := original
	copied.ID = ""
	copied.Name = UniqueName(original.Name+" copy", names)
	copied.LastConnectedAt = time.Time{}
	copied.Starred = false
	values := map[string]string{}
	for _, name := range []string{domain.SecretPassword, domain.SecretPassphrase, domain.SecretSecretAccessKey, domain.SecretSessionToken} {
		if value, found, _ := service.secrets.Get(domain.SecretName(identifier, name)); found {
			values[name] = value
		}
	}
	return service.ImportConnection(copied, values)
}

// MoveConnection puts a connection in a folder (empty for none) at a
// position.
func (service *Service) MoveConnection(identifier string, folderID string, position int) error {
	if err := service.repository.Move(identifier, folderID, position); err != nil {
		return err
	}
	service.changed()
	return nil
}

// SetStarred stars a connection, which lists it first in the bookmarks, or
// removes its star.
func (service *Service) SetStarred(identifier string, starred bool) error {
	if err := service.repository.SetStarred(identifier, starred); err != nil {
		return err
	}
	service.changed()
	return nil
}

// SaveFolder creates or renames a folder.
func (service *Service) SaveFolder(folder domain.Folder) (domain.Folder, error) {
	folder.Name = strings.TrimSpace(folder.Name)
	if folder.Name == "" {
		return domain.Folder{}, failures.New(failures.KindInvalidInput, "The folder needs a name")
	}
	if folder.ID == "" {
		folders, err := service.repository.Folders()
		if err != nil {
			return domain.Folder{}, err
		}
		folder.ID = domain.NewIdentifier()
		folder.CreatedAt = service.now()
		folder.Position = len(folders)
	}
	if err := service.repository.SaveFolder(folder); err != nil {
		return domain.Folder{}, err
	}
	service.changed()
	return folder, nil
}

// SetFolderCollapsed remembers whether a folder card is collapsed.
func (service *Service) SetFolderCollapsed(identifier string, collapsed bool) error {
	folders, err := service.repository.Folders()
	if err != nil {
		return err
	}
	for _, folder := range folders {
		if folder.ID == identifier {
			folder.Collapsed = collapsed
			if err := service.repository.SaveFolder(folder); err != nil {
				return err
			}
			service.changed()
			return nil
		}
	}
	return failures.New(failures.KindNotFound, "This folder no longer exists")
}

// DeleteFolder removes a folder; its connections stay, outside any folder.
func (service *Service) DeleteFolder(identifier string) error {
	if err := service.repository.DeleteFolder(identifier); err != nil {
		return err
	}
	service.changed()
	return nil
}

// TestSettings checks unsaved settings. Empty secrets use the stored ones
// of the connection being edited.
func (service *Service) TestSettings(connection domain.Connection, typed Secrets) (TestResult, error) {
	connection = connection.WithDefaults()
	if err := connection.Validate(); err != nil {
		return TestResult{}, err
	}
	if service.tester == nil {
		return TestResult{}, failures.New(failures.KindNotSupported, "Testing is not available")
	}
	values := map[string]string{}
	for name, value := range typed.values() {
		if value != "" {
			values[name] = value
		} else if connection.ID != "" {
			if stored, found, _ := service.secrets.Get(domain.SecretName(connection.ID, name)); found {
				values[name] = stored
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	return service.tester.Test(ctx, connection, values), nil
}

// TestConnection checks a saved connection.
func (service *Service) TestConnection(identifier string) (TestResult, error) {
	connection, err := service.repository.Get(identifier)
	if err != nil {
		return TestResult{}, err
	}
	return service.TestSettings(connection, Secrets{})
}

// Export writes every connection and folder, without secrets, to a JSON
// file.
func (service *Service) Export(path string) error {
	data, err := service.ExportData()
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// ExportFile is the export format.
type ExportFile struct {
	Version     int                 `json:"version"`
	Folders     []domain.Folder     `json:"folders"`
	Connections []domain.Connection `json:"connections"`
}

// ExportData returns the export as JSON text.
func (service *Service) ExportData() (string, error) {
	connections, err := service.repository.List()
	if err != nil {
		return "", err
	}
	folders, err := service.repository.Folders()
	if err != nil {
		return "", err
	}
	for index := range connections {
		connections[index].HasSecret = false
		connections[index].LastConnectedAt = time.Time{}
	}
	encoded, err := json.MarshalIndent(ExportFile{Version: exportVersion, Folders: folders, Connections: connections}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encoding the export: %w", err)
	}
	return string(encoded), nil
}

// KeysDirectory returns ~/.ssh, where the key file chooser opens.
func (service *Service) KeysDirectory() string {
	return filepath.Join(service.home, ".ssh")
}

// SSHHosts returns the aliases of ~/.ssh/config.
func (service *Service) SSHHosts() []string {
	configuration, err := sshconfiguration.Load(service.home)
	if err != nil {
		return []string{}
	}
	hosts := configuration.Hosts()
	if hosts == nil {
		return []string{}
	}
	return hosts
}

// DescribeSSHHost returns what ~/.ssh/config says of a host, for the hint
// under the Host field.
func (service *Service) DescribeSSHHost(alias string) sshconfiguration.Host {
	configuration, err := sshconfiguration.Load(service.home)
	if err != nil {
		return sshconfiguration.Host{Alias: alias}
	}
	return configuration.Resolve(alias)
}

// AWSProfiles returns the profiles of ~/.aws.
func (service *Service) AWSProfiles() []awsconfiguration.Profile {
	profiles, err := awsconfiguration.Profiles(service.home)
	if err != nil || profiles == nil {
		return []awsconfiguration.Profile{}
	}
	return profiles
}

// Providers returns the S3 provider presets.
func (service *Service) Providers() []domain.Provider {
	return domain.Providers()
}

// ParseQuickAddress reads what the quick connect bar holds.
func (service *Service) ParseQuickAddress(text string, fallback domain.Protocol) QuickTarget {
	return ParseAddress(text, fallback)
}

// TrustedCertificates lists the certificates the user trusted.
func (service *Service) TrustedCertificates() ([]domain.TrustedCertificate, error) {
	return service.certificates.List()
}

// RemoveTrustedCertificate forgets a trusted certificate.
func (service *Service) RemoveTrustedCertificate(identifier string) error {
	return service.certificates.Remove(identifier)
}

// ForgetAllSecrets removes every secret of every connection.
func (service *Service) ForgetAllSecrets() error {
	connections, err := service.repository.List()
	if err != nil {
		return err
	}
	for _, connection := range connections {
		service.deleteSecrets(connection.ID)
	}
	service.changed()
	return nil
}

// MarkConnected records that a connection was opened.
//
//wails:ignore
func (service *Service) MarkConnected(identifier string) {
	if err := service.repository.MarkConnected(identifier, service.now()); err == nil {
		service.changed()
	}
}

func (service *Service) hasSecret(connection domain.Connection) bool {
	names := []string{domain.SecretPassword}
	switch connection.Protocol {
	case domain.ProtocolSFTP:
		names = []string{domain.SecretPassword, domain.SecretPassphrase}
	case domain.ProtocolS3:
		names = []string{domain.SecretSecretAccessKey}
	}
	for _, name := range names {
		if _, found, err := service.secrets.Get(domain.SecretName(connection.ID, name)); found && err == nil {
			return true
		}
	}
	return false
}

func (service *Service) names() ([]string, error) {
	connections, err := service.repository.List()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(connections))
	for _, connection := range connections {
		names = append(names, connection.Name)
	}
	return names, nil
}

func (service *Service) changed() {
	service.publisher.Publish(domain.EventConnectionsChanged, domain.ConnectionsChangedEvent{})
}

// UniqueName returns name, or name (2), name (3)... not among taken, case
// ignored.
func UniqueName(name string, taken []string) string {
	used := map[string]bool{}
	for _, existing := range taken {
		used[strings.ToLower(existing)] = true
	}
	if !used[strings.ToLower(name)] {
		return name
	}
	for number := 2; ; number++ {
		candidate := fmt.Sprintf("%s (%d)", name, number)
		if !used[strings.ToLower(candidate)] {
			return candidate
		}
	}
}

var _ = sort.Strings

// Vault reads and keeps the secrets of saved connections for the sessions.
// It is not bound to the frontend: a stored secret never goes back to the
// window.
type Vault struct {
	service *Service
}

// Vault returns the secret access of the service, for src/app.
//
//wails:ignore
func (service *Service) Vault() Vault {
	return Vault{service: service}
}

// SecretOf reads a stored secret of a connection.
func (vault Vault) SecretOf(identifier string, name string) (string, bool) {
	value, found, err := vault.service.secrets.Get(domain.SecretName(identifier, name))
	return value, found && err == nil
}

// RememberSecret stores a secret typed in a prompt.
func (vault Vault) RememberSecret(identifier string, name string, value string) error {
	return vault.service.secrets.Set(domain.SecretName(identifier, name), value)
}
