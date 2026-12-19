// Package applicationpaths locates the files shuttle keeps on this computer:
// the database, user themes, plugins, the local copies of edited files and
// the optional logs.
package applicationpaths

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	applicationDirectoryName = "shuttle"
	privateDirectoryMode     = 0o700
)

// Paths holds the absolute locations of the application files.
type Paths struct {
	Root string
}

// dataDirectoryVariable names another folder for the data, such as a fresh
// one to try a first launch without touching the real data.
const dataDirectoryVariable = "SHUTTLE_DATA_DIRECTORY"

// Resolve returns the paths under the user configuration directory, or under
// the folder SHUTTLE_DATA_DIRECTORY names, and creates the directories that
// must exist.
func Resolve() (Paths, error) {
	if directory := os.Getenv(dataDirectoryVariable); directory != "" {
		return ResolveAt(directory)
	}
	configurationDirectory, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("locating the configuration directory: %w", err)
	}
	return ResolveAt(filepath.Join(configurationDirectory, applicationDirectoryName))
}

// ResolveAt returns the paths under an explicit root, used by tests.
func ResolveAt(root string) (Paths, error) {
	paths := Paths{Root: root}
	for _, directory := range []string{root, paths.ThemesDirectory(), paths.PluginsDirectory(), paths.RuntimeDirectory(), paths.EditsDirectory(), paths.StagingDirectory()} {
		if err := os.MkdirAll(directory, privateDirectoryMode); err != nil {
			return Paths{}, fmt.Errorf("creating %s: %w", directory, err)
		}
	}
	return paths, nil
}

// DatabaseFile is the sqlite database holding connections, the queue and the
// preferences.
func (paths Paths) DatabaseFile() string {
	return filepath.Join(paths.Root, "shuttle.db")
}

// ThemesDirectory holds user themes, one JSON file per theme.
func (paths Paths) ThemesDirectory() string {
	return filepath.Join(paths.Root, "themes")
}

// PluginsDirectory holds plugins, one directory per plugin.
func (paths Paths) PluginsDirectory() string {
	return filepath.Join(paths.Root, "plugins")
}

// RuntimeDirectory holds files the application makes while it runs.
func (paths Paths) RuntimeDirectory() string {
	return filepath.Join(paths.Root, "runtime")
}

// EditsDirectory holds the local copies of remote files open for editing.
func (paths Paths) EditsDirectory() string {
	return filepath.Join(paths.RuntimeDirectory(), "edits")
}

// StagingDirectory holds temporary files for copies between two servers and
// files downloaded to be opened.
func (paths Paths) StagingDirectory() string {
	return filepath.Join(paths.RuntimeDirectory(), "staging")
}

// LogsDirectory holds the protocol logs, when the user asks to keep them.
func (paths Paths) LogsDirectory() string {
	return filepath.Join(paths.Root, "logs")
}

// KeybindingsFile holds the user's keyboard shortcut overrides.
func (paths Paths) KeybindingsFile() string {
	return filepath.Join(paths.Root, "keybindings.json")
}
