package sessions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// Target is an entry an operation acts on.
type Target struct {
	Path     string `json:"path"`
	IsFolder bool   `json:"isFolder"`
}

// MakeFolder creates a folder in a session, or on the local disk.
func (service *Service) MakeFolder(sessionID string, path string) error {
	if strings.TrimSpace(baseFor(sessionID, path)) == "" {
		return failures.New(failures.KindInvalidInput, "The folder needs a name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		if _, err := fileSystem.Stat(ctx, path); err == nil {
			return failures.New(failures.KindConflict, fmt.Sprintf("%s already exists", baseFor(sessionID, path)))
		}
		return fileSystem.MakeFolder(ctx, path)
	})
	if err == nil {
		service.changedFolder(sessionID, parentFor(sessionID, path))
	}
	return err
}

// Rename gives an entry a new name or place. On S3, a folder is renamed
// object by object: run it through RenameFolder for progress.
func (service *Service) Rename(sessionID string, from string, to string) error {
	if from == to {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		if _, err := fileSystem.Stat(ctx, to); err == nil {
			return failures.New(failures.KindConflict, fmt.Sprintf("%s already exists", baseFor(sessionID, to)))
		}
		return fileSystem.Rename(ctx, from, to)
	})
	if err == nil {
		service.changedFolder(sessionID, parentFor(sessionID, from))
		service.changedFolder(sessionID, parentFor(sessionID, to))
	}
	return err
}

// Move puts entries into a folder of the same session.
func (service *Service) Move(sessionID string, paths []string, folder string) error {
	for _, path := range paths {
		destination := joinFor(sessionID, folder, baseFor(sessionID, path))
		if destination == path || strings.HasPrefix(folder+"/", path+"/") {
			continue
		}
		if err := service.Rename(sessionID, path, destination); err != nil {
			return err
		}
	}
	return nil
}

// Copy copies entries into a folder of the same session, on the server
// where it can.
func (service *Service) Copy(sessionID string, paths []string, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		copier, canCopy := fileSystem.(remote.Copier)
		if !canCopy {
			return failures.New(failures.KindNotSupported, "This server cannot copy files itself")
		}
		for _, path := range paths {
			destination := joinFor(sessionID, folder, baseFor(sessionID, path))
			if _, err := fileSystem.Stat(ctx, destination); err == nil {
				destination = service.freeName(ctx, fileSystem, sessionID, folder, baseFor(sessionID, path))
			}
			if err := copier.Copy(ctx, path, destination); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		service.changedFolder(sessionID, folder)
	}
	return err
}

// Duplicate copies a file next to itself as "name copy.ext".
func (service *Service) Duplicate(sessionID string, path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	folder := parentFor(sessionID, path)
	var destination string
	err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		destination = service.copyName(ctx, fileSystem, sessionID, folder, baseFor(sessionID, path))
		if copier, canCopy := fileSystem.(remote.Copier); canCopy {
			err := copier.Copy(ctx, path, destination)
			if !failures.Is(err, failures.KindNotSupported) {
				return err
			}
		}
		return streamCopy(ctx, fileSystem, path, fileSystem, destination)
	})
	if err == nil {
		service.changedFolder(sessionID, folder)
	}
	return destination, err
}

// copyName returns "name copy.ext", then "name copy 2.ext"...
func (service *Service) copyName(ctx context.Context, fileSystem remote.FileSystem, sessionID string, folder string, name string) string {
	extension := filepath.Ext(name)
	stem := strings.TrimSuffix(name, extension)
	for number := 1; ; number++ {
		candidate := stem + " copy" + extension
		if number > 1 {
			candidate = fmt.Sprintf("%s copy %d%s", stem, number, extension)
		}
		path := joinFor(sessionID, folder, candidate)
		if _, err := fileSystem.Stat(ctx, path); err != nil {
			return path
		}
	}
}

// freeName returns "name (2).ext", then "name (3).ext"...
func (service *Service) freeName(ctx context.Context, fileSystem remote.FileSystem, sessionID string, folder string, name string) string {
	for number := 2; ; number++ {
		path := joinFor(sessionID, folder, remote.KeepBothName(name, number))
		if _, err := fileSystem.Stat(ctx, path); err != nil {
			return path
		}
	}
}

// streamCopy copies a file through this computer, for servers without a
// copy command. Works on file systems that allow a read and a write at once.
func streamCopy(ctx context.Context, source remote.FileSystem, from string, destination remote.FileSystem, to string) error {
	entry, err := source.Stat(ctx, from)
	if err != nil {
		return err
	}
	if entry.IsFolder() {
		return failures.New(failures.KindNotSupported, "Folders are copied file by file through a transfer")
	}
	reader, err := source.OpenRead(ctx, from, 0)
	if err != nil {
		return err
	}
	defer reader.Close()
	writer, err := destination.OpenWrite(ctx, to, 0, remote.WriteOptions{Size: entry.Size, ModifiedAt: entry.ModifiedAt})
	if err != nil {
		return err
	}
	buffer := make([]byte, copyBufferSize)
	for {
		count, readErr := reader.Read(buffer)
		if count > 0 {
			if _, writeErr := writer.Write(buffer[:count]); writeErr != nil {
				_ = writer.Abort(ctx, false)
				return writeErr
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			_ = writer.Abort(ctx, false)
			return readErr
		}
	}
	_, err = writer.Commit(ctx)
	return err
}

const copyBufferSize = 256 * 1024

// CountEntries counts what a delete would remove under the targets, up to
// limit, for the confirmation.
func (service *Service) CountEntries(sessionID string, targets []Target, limit int) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	total := 0
	err := service.run(ctx, sessionID, true, func(fileSystem remote.FileSystem) error {
		for _, target := range targets {
			total++
			if !target.IsFolder {
				continue
			}
			count, err := remote.Count(ctx, fileSystem, target.Path, limit)
			if err != nil {
				return err
			}
			total += count
			if limit > 0 && total >= limit {
				return nil
			}
		}
		return nil
	})
	return total, err
}

// Delete removes entries in the background and returns the operation, whose
// progress comes as operation:progress events. Local entries go to the
// Trash.
func (service *Service) Delete(sessionID string, targets []Target) (string, error) {
	if len(targets) == 0 {
		return "", nil
	}
	if sessionID != LocalSessionID {
		if _, err := service.find(sessionID); err != nil {
			return "", err
		}
	}
	operationID := domain.NewIdentifier()
	ctx, cancel := context.WithCancel(context.Background())
	service.mutex.Lock()
	service.operations[operationID] = cancel
	service.mutex.Unlock()
	title := fmt.Sprintf("Deleting %d items", len(targets))
	if len(targets) == 1 {
		title = "Deleting " + baseFor(sessionID, targets[0].Path)
	}
	go service.deleteInBackground(ctx, operationID, sessionID, title, targets)
	return operationID, nil
}

func (service *Service) deleteInBackground(ctx context.Context, operationID string, sessionID string, title string, targets []Target) {
	defer service.finishOperation(operationID)
	progress := domain.OperationProgressEvent{OperationID: operationID, SessionID: sessionID, Title: title, Total: len(targets)}
	service.publish(domain.EventOperationProgress, progress)
	folders := map[string]bool{}
	var failure error
	if sessionID == LocalSessionID {
		for _, target := range targets {
			if err := moveToTrash(target.Path); err != nil {
				failure = err
				break
			}
			folders[parentFor(sessionID, target.Path)] = true
			progress.Done++
			service.publish(domain.EventOperationProgress, progress)
		}
	} else {
		lastPublished := time.Time{}
		for _, target := range targets {
			err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
				return remote.RemoveAll(ctx, fileSystem, target.Path, target.IsFolder, func(string) {
					if service.now().Sub(lastPublished) > progressInterval {
						lastPublished = service.now()
						service.publish(domain.EventOperationProgress, progress)
					}
				})
			})
			folders[parentFor(sessionID, target.Path)] = true
			if err != nil {
				failure = err
				break
			}
			progress.Done++
		}
	}
	for folder := range folders {
		service.changedFolder(sessionID, folder)
	}
	progress.Finished = true
	if failure != nil {
		progress.Failure = failures.MessageOf(failure)
		if ctx.Err() != nil {
			progress.Failure = "Stopped"
		}
	}
	service.publish(domain.EventOperationProgress, progress)
}

const progressInterval = 200 * time.Millisecond

// CancelOperation stops a background operation.
func (service *Service) CancelOperation(operationID string) {
	service.mutex.Lock()
	cancel, found := service.operations[operationID]
	service.mutex.Unlock()
	if found {
		cancel()
	}
}

func (service *Service) finishOperation(operationID string) {
	service.mutex.Lock()
	if cancel, found := service.operations[operationID]; found {
		cancel()
		delete(service.operations, operationID)
	}
	service.mutex.Unlock()
}

// SetPermissions changes the mode of entries, recursively when asked.
func (service *Service) SetPermissions(sessionID string, paths []string, mode uint32, recursive bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout()*time.Duration(len(paths)+1))
	defer cancel()
	err := service.run(ctx, sessionID, false, func(fileSystem remote.FileSystem) error {
		setter, canSet := fileSystem.(remote.PermissionSetter)
		if !canSet {
			return failures.New(failures.KindNotSupported, "This server does not support permissions")
		}
		for _, path := range paths {
			if err := setter.SetPermissions(ctx, path, mode, recursive); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && len(paths) > 0 {
		service.changedFolder(sessionID, parentFor(sessionID, paths[0]))
	}
	return err
}

// joinFor joins a folder and a name with the separator of the session.
func joinFor(sessionID string, folder string, name string) string {
	if sessionID == LocalSessionID {
		return filepath.Join(folder, name)
	}
	return remote.Join(folder, name)
}

func parentFor(sessionID string, path string) string {
	if sessionID == LocalSessionID {
		return filepath.Dir(path)
	}
	return remote.Parent(path)
}

func baseFor(sessionID string, path string) string {
	if sessionID == LocalSessionID {
		return filepath.Base(path)
	}
	return remote.Base(path)
}
