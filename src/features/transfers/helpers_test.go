package transfers

import (
	"database/sql"
	"os"
)

type sqlDatabase = sql.DB

func makeDirectory(path string) error { return os.MkdirAll(path, 0o755) }

func readFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	return string(content), err
}

func statFile(path string) (os.FileInfo, error) { return os.Stat(path) }
