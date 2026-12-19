// Package bookmarks keeps saved folders of connections, and local folders.
package bookmarks

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/database"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/failures"
)

// Service lets the frontend manage bookmarks.
type Service struct {
	database  *sql.DB
	publisher eventbus.Publisher
	now       func() time.Time
}

// NewService returns the bookmarks service.
func NewService(connection *sql.DB, publisher eventbus.Publisher) *Service {
	return &Service{database: connection, publisher: publisher, now: time.Now}
}

// Bookmarks returns every bookmark, grouped by connection and ordered.
func (service *Service) Bookmarks() ([]domain.Bookmark, error) {
	rows, err := service.database.Query(`SELECT id, COALESCE(connection_id, ''), name, path, position, created_at FROM bookmarks ORDER BY connection_id, position, name`)
	if err != nil {
		return nil, fmt.Errorf("reading bookmarks: %w", err)
	}
	defer rows.Close()
	bookmarks := []domain.Bookmark{}
	for rows.Next() {
		var bookmark domain.Bookmark
		var createdAt string
		if err := rows.Scan(&bookmark.ID, &bookmark.ConnectionID, &bookmark.Name, &bookmark.Path, &bookmark.Position, &createdAt); err != nil {
			return nil, fmt.Errorf("reading a bookmark: %w", err)
		}
		bookmark.CreatedAt = database.ParseTime(createdAt)
		bookmarks = append(bookmarks, bookmark)
	}
	return bookmarks, rows.Err()
}

// Save creates or renames a bookmark. An empty connection is a local folder.
func (service *Service) Save(bookmark domain.Bookmark) (domain.Bookmark, error) {
	bookmark.Name = strings.TrimSpace(bookmark.Name)
	if bookmark.Path == "" {
		return domain.Bookmark{}, failures.New(failures.KindInvalidInput, "The bookmark needs a folder")
	}
	if bookmark.Name == "" {
		bookmark.Name = lastElement(bookmark.Path)
	}
	if bookmark.ID == "" {
		bookmark.ID = domain.NewIdentifier()
		bookmark.CreatedAt = service.now()
		var position sql.NullInt64
		_ = service.database.QueryRow(`SELECT MAX(position) FROM bookmarks WHERE COALESCE(connection_id, '') = ?`, bookmark.ConnectionID).Scan(&position)
		if position.Valid {
			bookmark.Position = int(position.Int64) + 1
		}
	}
	var connection any
	if bookmark.ConnectionID != "" {
		connection = bookmark.ConnectionID
	}
	_, err := service.database.Exec(`INSERT INTO bookmarks (id, connection_id, name, path, position, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, path = excluded.path, position = excluded.position`,
		bookmark.ID, connection, bookmark.Name, bookmark.Path, bookmark.Position, database.FormatTime(bookmark.CreatedAt))
	if err != nil {
		return domain.Bookmark{}, fmt.Errorf("saving the bookmark: %w", err)
	}
	service.changed()
	return bookmark, nil
}

// Delete removes a bookmark.
func (service *Service) Delete(identifier string) error {
	if _, err := service.database.Exec(`DELETE FROM bookmarks WHERE id = ?`, identifier); err != nil {
		return fmt.Errorf("removing the bookmark: %w", err)
	}
	service.changed()
	return nil
}

// Move puts a bookmark at a position among those of its connection.
func (service *Service) Move(identifier string, position int) error {
	var connectionID string
	if err := service.database.QueryRow(`SELECT COALESCE(connection_id, '') FROM bookmarks WHERE id = ?`, identifier).Scan(&connectionID); err != nil {
		return failures.New(failures.KindNotFound, "This bookmark no longer exists")
	}
	rows, err := service.database.Query(`SELECT id FROM bookmarks WHERE COALESCE(connection_id, '') = ? AND id != ? ORDER BY position, name`, connectionID, identifier)
	if err != nil {
		return fmt.Errorf("moving the bookmark: %w", err)
	}
	siblings := []string{}
	for rows.Next() {
		var sibling string
		if err := rows.Scan(&sibling); err == nil {
			siblings = append(siblings, sibling)
		}
	}
	rows.Close()
	position = max(0, min(position, len(siblings)))
	ordered := append(append(append([]string{}, siblings[:position]...), identifier), siblings[position:]...)
	for index, current := range ordered {
		if _, err := service.database.Exec(`UPDATE bookmarks SET position = ? WHERE id = ?`, index, current); err != nil {
			return fmt.Errorf("moving the bookmark: %w", err)
		}
	}
	service.changed()
	return nil
}

// IsBookmarked tells whether a folder of a connection is bookmarked.
func (service *Service) IsBookmarked(connectionID string, path string) (bool, error) {
	var count int
	err := service.database.QueryRow(`SELECT COUNT(*) FROM bookmarks WHERE COALESCE(connection_id, '') = ? AND path = ?`, connectionID, path).Scan(&count)
	return count > 0, err
}

func (service *Service) changed() {
	service.publisher.Publish(domain.EventBookmarksChanged, domain.BookmarksChangedEvent{})
}

func lastElement(path string) string {
	trimmed := strings.TrimRight(path, "/\\")
	if trimmed == "" {
		return "/"
	}
	index := strings.LastIndexAny(trimmed, "/\\")
	return trimmed[index+1:]
}
