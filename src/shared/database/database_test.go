package database

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAppliesMigrationsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	first, err := Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	first.Close()
	second, err := Open(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer second.Close()
	var tableCount int
	if err := second.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('connections', 'transfers', 'transfer_batches', 'bookmarks', 'settings')`).Scan(&tableCount); err != nil {
		t.Fatal(err)
	}
	if tableCount != 5 {
		t.Fatalf("found %d tables, expected 5", tableCount)
	}
	var migrations int
	if err := second.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil || migrations != 2 {
		t.Fatalf("%d migrations recorded (%v)", migrations, err)
	}
}

func TestOpenRefusesNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	connection, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(`INSERT INTO schema_migrations (name) VALUES ('9999_future.sql')`); err != nil {
		t.Fatal(err)
	}
	connection.Close()
	if _, err := Open(path); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("open gave %v, expected ErrNewerSchema", err)
	}
}

func TestForeignKeysCascade(t *testing.T) {
	connection, err := OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	now := FormatTime(time.Now())
	statements := []string{
		`INSERT INTO connections (id, name, protocol, authentication, created_at, updated_at) VALUES ('c', 'n', 'sftp', 'agent', '` + now + `', '` + now + `')`,
		`INSERT INTO bookmarks (id, connection_id, name, path, created_at) VALUES ('b', 'c', 'n', '/', '` + now + `')`,
		`DELETE FROM connections WHERE id = 'c'`,
	}
	for _, statement := range statements {
		if _, err := connection.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := connection.QueryRow(`SELECT COUNT(*) FROM bookmarks`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("%d bookmarks left after deleting their connection", count)
	}
}

func TestTimesRoundTrip(t *testing.T) {
	when := time.Date(2026, 12, 18, 9, 12, 3, 456, time.FixedZone("CST", -6*3600))
	if got := ParseTime(FormatTime(when)); !got.Equal(when) {
		t.Fatalf("round trip gave %s", got)
	}
	if !ParseTime("not a time").IsZero() {
		t.Fatal("malformed text gives the zero time")
	}
}
