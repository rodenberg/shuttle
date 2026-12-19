// Package connections stores the saved servers and buckets, their folders
// and the certificates the user trusted. Secrets go to the secret store,
// never to the database.
package connections

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
	"shuttle/src/shared/failures"
)

// Repository reads and writes connections and folders.
type Repository struct {
	database *sql.DB
}

// NewRepository returns a repository backed by the database.
func NewRepository(connection *sql.DB) *Repository {
	return &Repository{database: connection}
}

// storedOptions is the JSON of the options column.
type storedOptions struct {
	SFTP *domain.SFTPOptions `json:"sftp,omitempty"`
	FTP  *domain.FTPOptions  `json:"ftp,omitempty"`
	S3   *domain.S3Options   `json:"s3,omitempty"`
}

const connectionColumns = `id, COALESCE(folder_id, ''), name, protocol, host, port, user_name, authentication,
	remote_start_path, local_start_path, color, notes, options, maximum_transfers, position,
	starred, created_at, updated_at, last_connected_at`

type scanner interface {
	Scan(destinations ...any) error
}

func scanConnection(row scanner) (domain.Connection, error) {
	var connection domain.Connection
	var protocol, options, createdAt, updatedAt, lastConnectedAt string
	err := row.Scan(&connection.ID, &connection.FolderID, &connection.Name, &protocol, &connection.Host, &connection.Port,
		&connection.User, &connection.Authentication, &connection.RemoteStartPath, &connection.LocalStartPath,
		&connection.Color, &connection.Notes, &options, &connection.MaximumTransfers, &connection.Position,
		&connection.Starred, &createdAt, &updatedAt, &lastConnectedAt)
	if err != nil {
		return domain.Connection{}, err
	}
	connection.Protocol = domain.Protocol(protocol)
	var decoded storedOptions
	if err := json.Unmarshal([]byte(options), &decoded); err != nil {
		return domain.Connection{}, fmt.Errorf("reading the options of %s: %w", connection.Name, err)
	}
	connection.SFTP, connection.FTP, connection.S3 = decoded.SFTP, decoded.FTP, decoded.S3
	connection.CreatedAt = database.ParseTime(createdAt)
	connection.UpdatedAt = database.ParseTime(updatedAt)
	connection.LastConnectedAt = database.ParseTime(lastConnectedAt)
	return connection.WithDefaults(), nil
}

// List returns every connection by folder and position.
func (repository *Repository) List() ([]domain.Connection, error) {
	rows, err := repository.database.Query(`SELECT ` + connectionColumns + ` FROM connections ORDER BY position, name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("listing connections: %w", err)
	}
	defer rows.Close()
	connections := []domain.Connection{}
	for rows.Next() {
		connection, err := scanConnection(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a connection: %w", err)
		}
		connections = append(connections, connection)
	}
	return connections, rows.Err()
}

// Get returns one connection.
func (repository *Repository) Get(identifier string) (domain.Connection, error) {
	connection, err := scanConnection(repository.database.QueryRow(`SELECT `+connectionColumns+` FROM connections WHERE id = ?`, identifier))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Connection{}, failures.New(failures.KindNotFound, "This connection no longer exists")
	}
	if err != nil {
		return domain.Connection{}, fmt.Errorf("reading connection %s: %w", identifier, err)
	}
	return connection, nil
}

// Save inserts or updates a connection. An update keeps the star, which
// SetStarred changes.
func (repository *Repository) Save(connection domain.Connection) error {
	options, err := json.Marshal(storedOptions{SFTP: connection.SFTP, FTP: connection.FTP, S3: connection.S3})
	if err != nil {
		return fmt.Errorf("encoding the options: %w", err)
	}
	var folder any
	if connection.FolderID != "" {
		folder = connection.FolderID
	}
	_, err = repository.database.Exec(`INSERT INTO connections (id, folder_id, name, protocol, host, port, user_name,
			authentication, remote_start_path, local_start_path, color, notes, options, maximum_transfers, position,
			starred, created_at, updated_at, last_connected_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET folder_id = excluded.folder_id, name = excluded.name, protocol = excluded.protocol,
			host = excluded.host, port = excluded.port, user_name = excluded.user_name, authentication = excluded.authentication,
			remote_start_path = excluded.remote_start_path, local_start_path = excluded.local_start_path, color = excluded.color,
			notes = excluded.notes, options = excluded.options, maximum_transfers = excluded.maximum_transfers,
			position = excluded.position, updated_at = excluded.updated_at`,
		connection.ID, folder, strings.TrimSpace(connection.Name), string(connection.Protocol), strings.TrimSpace(connection.Host),
		connection.Port, connection.User, connection.Authentication, connection.RemoteStartPath, connection.LocalStartPath,
		connection.Color, connection.Notes, string(options), connection.MaximumTransfers, connection.Position,
		connection.Starred, database.FormatTime(connection.CreatedAt), database.FormatTime(connection.UpdatedAt), formatOptionalTime(connection.LastConnectedAt))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: connections.name") {
			return failures.New(failures.KindConflict, fmt.Sprintf("A connection named %q already exists", connection.Name))
		}
		return fmt.Errorf("saving connection %s: %w", connection.Name, err)
	}
	return nil
}

// Delete removes a connection; bookmarks, tabs and history go with it.
func (repository *Repository) Delete(identifier string) error {
	if _, err := repository.database.Exec(`DELETE FROM connections WHERE id = ?`, identifier); err != nil {
		return fmt.Errorf("deleting connection %s: %w", identifier, err)
	}
	return nil
}

// Move puts a connection in a folder at a position, shifting the others.
func (repository *Repository) Move(identifier string, folderID string, position int) error {
	transaction, err := repository.database.Begin()
	if err != nil {
		return fmt.Errorf("moving a connection: %w", err)
	}
	defer transaction.Rollback()
	var folder any
	if folderID != "" {
		folder = folderID
	}
	rows, err := transaction.Query(`SELECT id FROM connections WHERE COALESCE(folder_id, '') = ? AND id != ? ORDER BY position, name COLLATE NOCASE`, folderID, identifier)
	if err != nil {
		return fmt.Errorf("moving a connection: %w", err)
	}
	siblings := []string{}
	for rows.Next() {
		var sibling string
		if err := rows.Scan(&sibling); err != nil {
			rows.Close()
			return fmt.Errorf("moving a connection: %w", err)
		}
		siblings = append(siblings, sibling)
	}
	rows.Close()
	position = max(0, min(position, len(siblings)))
	ordered := append(append(append([]string{}, siblings[:position]...), identifier), siblings[position:]...)
	for index, current := range ordered {
		if _, err := transaction.Exec(`UPDATE connections SET folder_id = ?, position = ? WHERE id = ?`, folder, index, current); err != nil {
			return fmt.Errorf("moving a connection: %w", err)
		}
	}
	return transaction.Commit()
}

// MarkConnected records when a connection was last opened.
func (repository *Repository) MarkConnected(identifier string, when time.Time) error {
	if _, err := repository.database.Exec(`UPDATE connections SET last_connected_at = ? WHERE id = ?`, database.FormatTime(when), identifier); err != nil {
		return fmt.Errorf("recording the connection time: %w", err)
	}
	return nil
}

// SetStarred stars a connection or removes its star.
func (repository *Repository) SetStarred(identifier string, starred bool) error {
	result, err := repository.database.Exec(`UPDATE connections SET starred = ? WHERE id = ?`, starred, identifier)
	if err != nil {
		return fmt.Errorf("starring connection %s: %w", identifier, err)
	}
	if count, err := result.RowsAffected(); err == nil && count == 0 {
		return failures.New(failures.KindNotFound, "This connection no longer exists")
	}
	return nil
}

// NextPosition returns the position after the last connection of a folder.
func (repository *Repository) NextPosition(folderID string) (int, error) {
	var position sql.NullInt64
	if err := repository.database.QueryRow(`SELECT MAX(position) FROM connections WHERE COALESCE(folder_id, '') = ?`, folderID).Scan(&position); err != nil {
		return 0, fmt.Errorf("reading positions: %w", err)
	}
	if !position.Valid {
		return 0, nil
	}
	return int(position.Int64) + 1, nil
}

// Folders returns the folders by position.
func (repository *Repository) Folders() ([]domain.Folder, error) {
	rows, err := repository.database.Query(`SELECT id, name, position, collapsed, created_at FROM connection_folders ORDER BY position, name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("listing folders: %w", err)
	}
	defer rows.Close()
	folders := []domain.Folder{}
	for rows.Next() {
		var folder domain.Folder
		var createdAt string
		if err := rows.Scan(&folder.ID, &folder.Name, &folder.Position, &folder.Collapsed, &createdAt); err != nil {
			return nil, fmt.Errorf("reading a folder: %w", err)
		}
		folder.CreatedAt = database.ParseTime(createdAt)
		folders = append(folders, folder)
	}
	return folders, rows.Err()
}

// SaveFolder inserts or updates a folder.
func (repository *Repository) SaveFolder(folder domain.Folder) error {
	_, err := repository.database.Exec(`INSERT INTO connection_folders (id, name, position, collapsed, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, position = excluded.position, collapsed = excluded.collapsed`,
		folder.ID, strings.TrimSpace(folder.Name), folder.Position, folder.Collapsed, database.FormatTime(folder.CreatedAt))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return failures.New(failures.KindConflict, fmt.Sprintf("A folder named %q already exists", folder.Name))
		}
		return fmt.Errorf("saving folder %s: %w", folder.Name, err)
	}
	return nil
}

// DeleteFolder removes a folder; its connections move out of it.
func (repository *Repository) DeleteFolder(identifier string) error {
	if _, err := repository.database.Exec(`DELETE FROM connection_folders WHERE id = ?`, identifier); err != nil {
		return fmt.Errorf("deleting folder %s: %w", identifier, err)
	}
	return nil
}

func formatOptionalTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return database.FormatTime(value)
}
