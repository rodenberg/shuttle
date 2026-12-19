package sessions

import (
	"database/sql"
	"fmt"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
)

// tabsRepository keeps the tabs restored at the next launch.
type tabsRepository struct {
	database *sql.DB
}

func (repository *tabsRepository) list() ([]domain.SavedTab, error) {
	rows, err := repository.database.Query(`SELECT id, COALESCE(connection_id, ''), quick_address, position, local_path, remote_path, local_pane_hidden, selected FROM session_tabs ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("reading the saved tabs: %w", err)
	}
	defer rows.Close()
	tabs := []domain.SavedTab{}
	for rows.Next() {
		var tab domain.SavedTab
		if err := rows.Scan(&tab.ID, &tab.ConnectionID, &tab.QuickAddress, &tab.Position, &tab.LocalPath, &tab.RemotePath, &tab.LocalHidden, &tab.Selected); err != nil {
			return nil, fmt.Errorf("reading a saved tab: %w", err)
		}
		tabs = append(tabs, tab)
	}
	return tabs, rows.Err()
}

func (repository *tabsRepository) replace(tabs []domain.SavedTab) error {
	transaction, err := repository.database.Begin()
	if err != nil {
		return fmt.Errorf("saving the tabs: %w", err)
	}
	defer transaction.Rollback()
	if _, err := transaction.Exec(`DELETE FROM session_tabs`); err != nil {
		return fmt.Errorf("saving the tabs: %w", err)
	}
	for index, tab := range tabs {
		var connection any
		if tab.ConnectionID != "" {
			connection = tab.ConnectionID
		}
		if _, err := transaction.Exec(`INSERT INTO session_tabs (id, connection_id, quick_address, position, local_path, remote_path, local_pane_hidden, selected)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, domain.NewIdentifier(), connection, tab.QuickAddress, index, tab.LocalPath, tab.RemotePath, tab.LocalHidden, tab.Selected); err != nil {
			return fmt.Errorf("saving a tab: %w", err)
		}
	}
	return transaction.Commit()
}

// SavedTabs returns the tabs of the last launch, empty when the user turned
// restoring off.
func (service *Service) SavedTabs() ([]domain.SavedTab, error) {
	if !service.preferences().RestoreTabs {
		return []domain.SavedTab{}, nil
	}
	return service.tabs.list()
}

// SaveTabs stores the open tabs, the selected one marked. Quick
// connections are kept without their secret.
func (service *Service) SaveTabs(selectedSessionID string) error {
	tabs := []domain.SavedTab{}
	service.mutex.Lock()
	sessions := make([]*live, 0, len(service.order))
	for _, identifier := range service.order {
		sessions = append(sessions, service.sessions[identifier])
	}
	service.mutex.Unlock()
	for _, session := range sessions {
		state := session.snapshot()
		tab := domain.SavedTab{
			ConnectionID: state.ConnectionID,
			LocalPath:    state.LocalPath,
			RemotePath:   state.RemotePath,
			LocalHidden:  state.LocalHidden,
			Selected:     state.ID == selectedSessionID,
		}
		if state.Quick {
			tab.QuickAddress = state.Address
		}
		tabs = append(tabs, tab)
	}
	return service.tabs.replace(tabs)
}

// historyLimit is how many past sessions are kept.
const historyLimit = 200

// historyRepository keeps the past sessions.
type historyRepository struct {
	database *sql.DB
}

func (repository *historyRepository) start(entry domain.HistoryEntry) error {
	var connection any
	if entry.ConnectionID != "" {
		connection = entry.ConnectionID
	}
	_, err := repository.database.Exec(`INSERT INTO connection_history (id, connection_id, name, protocol, address, connected_at) VALUES (?, ?, ?, ?, ?, ?)`,
		entry.ID, connection, entry.Name, string(entry.Protocol), entry.Address, database.FormatTime(entry.ConnectedAt))
	if err != nil {
		return fmt.Errorf("recording the history: %w", err)
	}
	_, err = repository.database.Exec(`DELETE FROM connection_history WHERE id NOT IN (SELECT id FROM connection_history ORDER BY connected_at DESC LIMIT ?)`, historyLimit)
	if err != nil {
		return fmt.Errorf("trimming the history: %w", err)
	}
	return nil
}

func (repository *historyRepository) end(identifier string, when time.Time) error {
	_, err := repository.database.Exec(`UPDATE connection_history SET disconnected_at = ? WHERE id = ? AND disconnected_at = ''`, database.FormatTime(when), identifier)
	return err
}

func (repository *historyRepository) addBytes(identifier string, uploaded int64, downloaded int64) error {
	_, err := repository.database.Exec(`UPDATE connection_history SET bytes_uploaded = bytes_uploaded + ?, bytes_downloaded = bytes_downloaded + ? WHERE id = ?`, uploaded, downloaded, identifier)
	return err
}

func (repository *historyRepository) list(limit int) ([]domain.HistoryEntry, error) {
	rows, err := repository.database.Query(`SELECT id, COALESCE(connection_id, ''), name, protocol, address, connected_at, disconnected_at, bytes_uploaded, bytes_downloaded
		FROM connection_history ORDER BY connected_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("reading the history: %w", err)
	}
	defer rows.Close()
	entries := []domain.HistoryEntry{}
	for rows.Next() {
		var entry domain.HistoryEntry
		var protocol, connectedAt, disconnectedAt string
		if err := rows.Scan(&entry.ID, &entry.ConnectionID, &entry.Name, &protocol, &entry.Address, &connectedAt, &disconnectedAt, &entry.BytesUploaded, &entry.BytesDownloaded); err != nil {
			return nil, fmt.Errorf("reading the history: %w", err)
		}
		entry.Protocol = domain.Protocol(protocol)
		entry.ConnectedAt = database.ParseTime(connectedAt)
		entry.DisconnectedAt = database.ParseTime(disconnectedAt)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// historyShown is how many past sessions the clock view lists.
const historyShown = 50

// quickHistoryShown is how many quick connections the clock view lists.
const quickHistoryShown = 10

// History is what the clock view of the sidebar lists.
type History struct {
	Sessions []domain.HistoryEntry `json:"sessions"`
	// Quick are the last quick connections, without secrets.
	Quick []domain.HistoryEntry `json:"quick"`
}

// History returns the last sessions and quick connections.
func (service *Service) History() (History, error) {
	entries, err := service.history.list(historyLimit)
	if err != nil {
		return History{}, err
	}
	history := History{Sessions: []domain.HistoryEntry{}, Quick: []domain.HistoryEntry{}}
	seenQuick := map[string]bool{}
	for _, entry := range entries {
		if entry.ConnectionID == "" {
			if !seenQuick[entry.Address] && len(history.Quick) < quickHistoryShown {
				seenQuick[entry.Address] = true
				history.Quick = append(history.Quick, entry)
			}
		}
		if len(history.Sessions) < historyShown {
			history.Sessions = append(history.Sessions, entry)
		}
	}
	return history, nil
}

// ClearHistory forgets every past session.
func (service *Service) ClearHistory() error {
	if _, err := service.dependencies.Database.Exec(`DELETE FROM connection_history`); err != nil {
		return fmt.Errorf("clearing the history: %w", err)
	}
	service.publish(domain.EventHistoryChanged, domain.HistoryChangedEvent{})
	return nil
}

func (service *Service) startHistory(session *live) {
	state := session.snapshot()
	entry := domain.HistoryEntry{
		ID:           domain.NewIdentifier(),
		ConnectionID: state.ConnectionID,
		Name:         state.Name,
		Protocol:     state.Protocol,
		Address:      state.Address,
		ConnectedAt:  service.now(),
	}
	if service.history.start(entry) == nil {
		session.mutex.Lock()
		session.historyID = entry.ID
		session.mutex.Unlock()
		service.publish(domain.EventHistoryChanged, domain.HistoryChangedEvent{})
	}
}

func (service *Service) endHistory(session *live) {
	session.mutex.Lock()
	identifier := session.historyID
	session.historyID = ""
	session.mutex.Unlock()
	if identifier != "" && service.history.end(identifier, service.now()) == nil {
		service.publish(domain.EventHistoryChanged, domain.HistoryChangedEvent{})
	}
}

// recordQuickHistory is a no-op placeholder: quick connections enter the
// history when they connect, like the others.
func (service *Service) recordQuickHistory(domain.Connection) {}

// AddTransferredBytes counts the bytes a transfer moved for a session.
//
//wails:ignore
func (service *Service) AddTransferredBytes(sessionID string, uploaded int64, downloaded int64) {
	session, err := service.find(sessionID)
	if err != nil {
		return
	}
	session.mutex.Lock()
	identifier := session.historyID
	session.mutex.Unlock()
	if identifier != "" {
		_ = service.history.addBytes(identifier, uploaded, downloaded)
	}
}
