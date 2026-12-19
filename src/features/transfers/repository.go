package transfers

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
)

// batch is the transfers made by one action.
type batch struct {
	ID                 string
	ConnectionID       string
	SessionID          string
	SourceConnectionID string
	SourceSessionID    string
	ConnectionName     string
	Direction          string
	SourceRoot         string
	DestinationRoot    string
	Origin             string
	ConflictPolicy     string
	ConflictDecision   string
	CreatedAt          time.Time
}

// row is a transfer as stored, with what only the engine reads.
type row struct {
	domain.Transfer
	SourceModifiedAt time.Time
	ResumeState      string
}

// repository stores the queue. The scheduler holds nothing that cannot be
// rebuilt from it.
type repository struct {
	database *sql.DB
}

func (repository *repository) saveBatch(value batch) error {
	var connection any
	if value.ConnectionID != "" {
		connection = value.ConnectionID
	}
	_, err := repository.database.Exec(`INSERT INTO transfer_batches (id, connection_id, source_connection_id, source_session_id, session_id,
			connection_name, direction, source_root, destination_root, origin, conflict_policy, conflict_decision, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		value.ID, connection, value.SourceConnectionID, value.SourceSessionID, value.SessionID, value.ConnectionName, value.Direction,
		value.SourceRoot, value.DestinationRoot, value.Origin, value.ConflictPolicy, value.ConflictDecision, database.FormatTime(value.CreatedAt))
	if err != nil {
		return fmt.Errorf("saving a batch: %w", err)
	}
	return nil
}

const batchColumns = `id, COALESCE(connection_id, ''), source_connection_id, source_session_id, session_id, connection_name, direction,
	source_root, destination_root, origin, conflict_policy, conflict_decision, created_at`

func (repository *repository) batch(identifier string) (batch, error) {
	var value batch
	var createdAt string
	err := repository.database.QueryRow(`SELECT `+batchColumns+` FROM transfer_batches WHERE id = ?`, identifier).Scan(
		&value.ID, &value.ConnectionID, &value.SourceConnectionID, &value.SourceSessionID, &value.SessionID, &value.ConnectionName,
		&value.Direction, &value.SourceRoot, &value.DestinationRoot, &value.Origin, &value.ConflictPolicy, &value.ConflictDecision, &createdAt)
	if err != nil {
		return batch{}, fmt.Errorf("reading batch %s: %w", identifier, err)
	}
	value.CreatedAt = database.ParseTime(createdAt)
	return value, nil
}

func (repository *repository) setDecision(batchID string, decision string) error {
	_, err := repository.database.Exec(`UPDATE transfer_batches SET conflict_decision = ? WHERE id = ?`, decision, batchID)
	return err
}

func (repository *repository) insert(transfer row) error {
	_, err := repository.database.Exec(`INSERT INTO transfers (id, batch_id, local_path, remote_path, size_bytes, status, source_modified_at, position, queued_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM transfers), ?)`,
		transfer.ID, transfer.BatchID, transfer.LocalPath, transfer.RemotePath, transfer.SizeBytes, transfer.Status,
		formatOptional(transfer.SourceModifiedAt), database.FormatTime(transfer.QueuedAt))
	if err != nil {
		return fmt.Errorf("queuing %s: %w", transfer.LocalPath, err)
	}
	return nil
}

const transferColumns = `t.id, t.batch_id, COALESCE(b.connection_id, ''), b.session_id, b.connection_name, b.direction, t.local_path, t.remote_path,
	t.size_bytes, t.transferred_bytes, t.status, t.attempts, t.verification, t.failure_kind, t.failure_message, t.failure_detail,
	t.position, t.queued_at, t.started_at, t.finished_at, t.source_modified_at, t.resume_state`

func scanRow(scanner interface{ Scan(...any) error }) (row, error) {
	var value row
	var queuedAt, startedAt, finishedAt, sourceModifiedAt string
	err := scanner.Scan(&value.ID, &value.BatchID, &value.ConnectionID, &value.SessionID, &value.ConnectionName, &value.Direction,
		&value.LocalPath, &value.RemotePath, &value.SizeBytes, &value.TransferredBytes, &value.Status, &value.Attempts,
		&value.Verification, &value.FailureKind, &value.FailureMessage, &value.FailureDetail, &value.Position,
		&queuedAt, &startedAt, &finishedAt, &sourceModifiedAt, &value.ResumeState)
	if err != nil {
		return row{}, err
	}
	value.QueuedAt = database.ParseTime(queuedAt)
	value.StartedAt = database.ParseTime(startedAt)
	value.FinishedAt = database.ParseTime(finishedAt)
	value.SourceModifiedAt = database.ParseTime(sourceModifiedAt)
	value.CanResume = value.ResumeState != "" && value.ResumeState != "{}" && value.TransferredBytes > 0
	return value, nil
}

func (repository *repository) get(identifier string) (row, error) {
	value, err := scanRow(repository.database.QueryRow(`SELECT `+transferColumns+` FROM transfers t JOIN transfer_batches b ON b.id = t.batch_id WHERE t.id = ?`, identifier))
	if err != nil {
		return row{}, fmt.Errorf("reading transfer %s: %w", identifier, err)
	}
	return value, nil
}

// list returns the transfers of the statuses, queue order first.
func (repository *repository) list(statuses []string, limit int, newestFirst bool) ([]row, error) {
	query := `SELECT ` + transferColumns + ` FROM transfers t JOIN transfer_batches b ON b.id = t.batch_id`
	arguments := []any{}
	if len(statuses) > 0 {
		query += ` WHERE t.status IN (` + strings.TrimSuffix(strings.Repeat("?,", len(statuses)), ",") + `)`
		for _, status := range statuses {
			arguments = append(arguments, status)
		}
	}
	if newestFirst {
		query += ` ORDER BY t.finished_at DESC, t.position DESC`
	} else {
		query += ` ORDER BY t.position`
	}
	if limit > 0 {
		query += ` LIMIT ?`
		arguments = append(arguments, limit)
	}
	rows, err := repository.database.Query(query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("listing transfers: %w", err)
	}
	defer rows.Close()
	result := []row{}
	for rows.Next() {
		value, err := scanRow(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a transfer: %w", err)
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (repository *repository) counts() (map[string]int, error) {
	rows, err := repository.database.Query(`SELECT status, COUNT(*) FROM transfers GROUP BY status`)
	if err != nil {
		return nil, fmt.Errorf("counting transfers: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

func (repository *repository) setStatus(identifier string, status string, now time.Time) error {
	query := `UPDATE transfers SET status = ? WHERE id = ?`
	arguments := []any{status, identifier}
	switch status {
	case domain.TransferActive:
		query = `UPDATE transfers SET status = ?, started_at = ?, failure_kind = '', failure_message = '', failure_detail = '' WHERE id = ?`
		arguments = []any{status, database.FormatTime(now), identifier}
	case domain.TransferFinished, domain.TransferCanceled, domain.TransferSkipped, domain.TransferFailed:
		query = `UPDATE transfers SET status = ?, finished_at = ? WHERE id = ?`
		arguments = []any{status, database.FormatTime(now), identifier}
	case domain.TransferQueued:
		query = `UPDATE transfers SET status = ?, failure_kind = '', failure_message = '', failure_detail = '' WHERE id = ?`
	}
	if _, err := repository.database.Exec(query, arguments...); err != nil {
		return fmt.Errorf("updating transfer %s: %w", identifier, err)
	}
	return nil
}

func (repository *repository) setProgress(identifier string, transferred int64) error {
	_, err := repository.database.Exec(`UPDATE transfers SET transferred_bytes = ? WHERE id = ?`, transferred, identifier)
	return err
}

func (repository *repository) setResumeState(identifier string, state string) error {
	_, err := repository.database.Exec(`UPDATE transfers SET resume_state = ? WHERE id = ?`, state, identifier)
	return err
}

func (repository *repository) setSource(identifier string, size int64, modified time.Time) error {
	_, err := repository.database.Exec(`UPDATE transfers SET size_bytes = ?, source_modified_at = ? WHERE id = ?`, size, formatOptional(modified), identifier)
	return err
}

func (repository *repository) setDestination(identifier string, destination string, local bool) error {
	column := "remote_path"
	if local {
		column = "local_path"
	}
	_, err := repository.database.Exec(`UPDATE transfers SET `+column+` = ? WHERE id = ?`, destination, identifier)
	return err
}

func (repository *repository) incrementAttempts(identifier string) error {
	_, err := repository.database.Exec(`UPDATE transfers SET attempts = attempts + 1 WHERE id = ?`, identifier)
	return err
}

func (repository *repository) finish(identifier string, verification string, size int64, now time.Time) error {
	_, err := repository.database.Exec(`UPDATE transfers SET status = ?, verification = ?, transferred_bytes = ?, size_bytes = ?,
		resume_state = '{}', finished_at = ?, failure_kind = '', failure_message = '', failure_detail = '' WHERE id = ?`,
		domain.TransferFinished, verification, size, size, database.FormatTime(now), identifier)
	return err
}

func (repository *repository) fail(identifier string, kind string, message string, detail string, now time.Time) error {
	_, err := repository.database.Exec(`UPDATE transfers SET status = ?, failure_kind = ?, failure_message = ?, failure_detail = ?, finished_at = ? WHERE id = ?`,
		domain.TransferFailed, kind, message, detail, database.FormatTime(now), identifier)
	return err
}

func (repository *repository) reset(identifier string) error {
	_, err := repository.database.Exec(`UPDATE transfers SET transferred_bytes = 0, resume_state = '{}' WHERE id = ?`, identifier)
	return err
}

func (repository *repository) moveToTop(identifier string) error {
	_, err := repository.database.Exec(`UPDATE transfers SET position = (SELECT COALESCE(MIN(position), 0) - 1 FROM transfers) WHERE id = ?`, identifier)
	return err
}

// updateStatuses changes every transfer of one status to another.
func (repository *repository) updateStatuses(from []string, to string) (int64, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(from)), ",")
	arguments := []any{to}
	for _, status := range from {
		arguments = append(arguments, status)
	}
	result, err := repository.database.Exec(`UPDATE transfers SET status = ? WHERE status IN (`+placeholders+`)`, arguments...)
	if err != nil {
		return 0, fmt.Errorf("updating transfers: %w", err)
	}
	return result.RowsAffected()
}

func (repository *repository) deleteStatuses(statuses []string) error {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(statuses)), ",")
	arguments := []any{}
	for _, status := range statuses {
		arguments = append(arguments, status)
	}
	if _, err := repository.database.Exec(`DELETE FROM transfers WHERE status IN (`+placeholders+`)`, arguments...); err != nil {
		return fmt.Errorf("clearing transfers: %w", err)
	}
	return repository.deleteEmptyBatches()
}

func (repository *repository) delete(identifier string) error {
	if _, err := repository.database.Exec(`DELETE FROM transfers WHERE id = ?`, identifier); err != nil {
		return fmt.Errorf("removing a transfer: %w", err)
	}
	return repository.deleteEmptyBatches()
}

func (repository *repository) deleteEmptyBatches() error {
	_, err := repository.database.Exec(`DELETE FROM transfer_batches WHERE id NOT IN (SELECT DISTINCT batch_id FROM transfers)`)
	return err
}

// deleteOlderThan removes finished and canceled transfers older than the
// date, with their batches once empty.
func (repository *repository) deleteOlderThan(when time.Time) error {
	if _, err := repository.database.Exec(`DELETE FROM transfers WHERE status IN (?, ?, ?) AND finished_at < ?`,
		domain.TransferFinished, domain.TransferCanceled, domain.TransferSkipped, database.FormatTime(when)); err != nil {
		return fmt.Errorf("removing old transfers: %w", err)
	}
	return repository.deleteEmptyBatches()
}

// batchCounts returns how many transfers of a batch are in each status.
func (repository *repository) batchCounts(batchID string) (map[string]int, error) {
	rows, err := repository.database.Query(`SELECT status, COUNT(*) FROM transfers WHERE batch_id = ? GROUP BY status`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		counts[status] = count
	}
	return counts, rows.Err()
}

// countForConnection counts the unfinished transfers of a connection.
func (repository *repository) countForConnection(connectionID string) (int, error) {
	var count int
	err := repository.database.QueryRow(`SELECT COUNT(*) FROM transfers t JOIN transfer_batches b ON b.id = t.batch_id
		WHERE (b.connection_id = ? OR b.source_connection_id = ?) AND t.status IN (?, ?, ?)`,
		connectionID, connectionID, domain.TransferQueued, domain.TransferActive, domain.TransferPaused).Scan(&count)
	return count, err
}

func (repository *repository) idsForConnection(connectionID string) ([]string, error) {
	rows, err := repository.database.Query(`SELECT t.id FROM transfers t JOIN transfer_batches b ON b.id = t.batch_id
		WHERE (b.connection_id = ? OR b.source_connection_id = ?) AND t.status IN (?, ?, ?)`,
		connectionID, connectionID, domain.TransferQueued, domain.TransferActive, domain.TransferPaused)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	identifiers := []string{}
	for rows.Next() {
		var identifier string
		if err := rows.Scan(&identifier); err != nil {
			return nil, err
		}
		identifiers = append(identifiers, identifier)
	}
	return identifiers, rows.Err()
}

func formatOptional(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return database.FormatTime(value)
}
