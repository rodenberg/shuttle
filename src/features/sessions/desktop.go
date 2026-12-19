package sessions

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// moveToTrash moves a local entry to the Trash, under a free name.
func moveToTrash(path string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locating the Trash: %w", err)
	}
	if runtime.GOOS != "darwin" {
		trash := filepath.Join(home, ".local", "share", "Trash", "files")
		if err := os.MkdirAll(trash, 0o700); err != nil {
			return fmt.Errorf("creating the Trash: %w", err)
		}
		return renameIntoFolder(path, trash)
	}
	return renameIntoFolder(path, filepath.Join(home, ".Trash"))
}

func renameIntoFolder(path string, folder string) error {
	name := filepath.Base(path)
	destination := filepath.Join(folder, name)
	for number := 2; ; number++ {
		if _, err := os.Lstat(destination); os.IsNotExist(err) {
			break
		}
		destination = filepath.Join(folder, remote.KeepBothName(name, number))
	}
	if err := os.Rename(path, destination); err != nil {
		return failures.Wrap(failures.KindPermissionDenied, "Could not move "+name+" to the Trash", err)
	}
	return nil
}

// openWithSystem opens a file or folder with its default application.
func openWithSystem(path string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.Command("/usr/bin/open", path)
	case "windows":
		command = exec.Command("cmd", "/c", "start", "", path)
	default:
		command = exec.Command("xdg-open", path)
	}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("opening %s: %w: %s", path, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// OpenLocal opens a local file with its default application.
func (service *Service) OpenLocal(path string) error {
	return openWithSystem(path)
}

// RevealLocal shows a local file in Finder.
func (service *Service) RevealLocal(path string) error {
	if runtime.GOOS == "darwin" {
		if output, err := exec.Command("/usr/bin/open", "-R", path).CombinedOutput(); err != nil {
			return fmt.Errorf("revealing %s: %w: %s", path, err, output)
		}
		return nil
	}
	return openWithSystem(filepath.Dir(path))
}

// LocalHome returns the user's home folder, where the local pane opens.
func (service *Service) LocalHome() string {
	return service.local.Info().HomePath
}

// LocalExists tells whether a local folder exists, and returns the nearest
// one that does.
func (service *Service) LocalExists(path string) string {
	for current := path; ; current = filepath.Dir(current) {
		if information, err := os.Stat(current); err == nil && information.IsDir() {
			return current
		}
		if current == filepath.Dir(current) {
			return service.LocalHome()
		}
	}
}

// openTimeout bounds the download of a file to open.
const openTimeout = 10 * time.Minute

// OpenRemote downloads a remote file to the staging folder and opens it
// with its default application.
func (service *Service) OpenRemote(sessionID string, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	folder := filepath.Join(service.dependencies.StagingDirectory, "open", sessionID)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", folder, err)
	}
	destination := filepath.Join(folder, remote.Base(path))
	err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		reader, err := fileSystem.OpenRead(ctx, path, 0)
		if err != nil {
			return err
		}
		defer reader.Close()
		file, err := os.Create(destination)
		if err != nil {
			return fmt.Errorf("creating %s: %w", destination, err)
		}
		if _, err := io.Copy(file, reader); err != nil {
			file.Close()
			return failures.Wrap(failures.KindConnectionLost, "The download stopped", err)
		}
		return file.Close()
	})
	if err != nil {
		return err
	}
	return openWithSystem(destination)
}
