// Package editing opens remote files in a local editor and uploads them
// again each time they are saved.
package editing

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/database"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/failures"
	"shuttle/src/shared/preferences"
)

// Setting keys of the editing feature.
const (
	keyEditor       = "editing.editor"
	keyUploadOnSave = "editing.uploadOnSave"
)

// Upload on save modes.
const (
	UploadAsk    = "ask"
	UploadAlways = "always"
	UploadNever  = "never"
)

const (
	saveDebounce    = 500 * time.Millisecond
	transferTimeout = 30 * time.Minute
	privateFolder   = 0o700
)

// Transfers is what editing needs to move the files, wired in src/app.
type Transfers interface {
	// Download copies a remote file to a local path and returns what the
	// remote file was.
	Download(ctx context.Context, sessionID string, remotePath string, localPath string) (domain.Entry, error)
	Upload(ctx context.Context, sessionID string, localPath string, remotePath string) error
	Stat(sessionID string, remotePath string) (domain.Entry, error)
	SessionName(sessionID string) (string, string)
}

// Preferences are the settings of editing.
type Preferences struct {
	Editor       string `json:"editor"`
	UploadOnSave string `json:"uploadOnSave"`
}

type edit struct {
	domain.RemoteEdit
	decision string
	timer    *time.Timer
	// uploading serialises the uploads of one file: a second save waits for
	// the first upload.
	uploading sync.Mutex
}

// Service watches the local copies of edited files.
type Service struct {
	database  *sql.DB
	settings  preferences.Store
	publisher eventbus.Publisher
	prompts   remote.Prompter
	transfers Transfers
	directory string
	now       func() time.Time

	mutex   sync.Mutex
	edits   map[string]*edit
	watcher *fsnotify.Watcher
	watched map[string]int
}

// NewService returns the editing service; directory holds the local copies.
func NewService(connection *sql.DB, settings preferences.Store, publisher eventbus.Publisher, prompts remote.Prompter, transfers Transfers, directory string) *Service {
	return &Service{database: connection, settings: settings, publisher: publisher, prompts: prompts, transfers: transfers, directory: directory, now: time.Now, edits: map[string]*edit{}, watched: map[string]int{}}
}

// Start removes the copies of last time and starts watching.
//
//wails:ignore
func (service *Service) Start() error {
	if _, err := service.database.Exec(`DELETE FROM remote_edits`); err != nil {
		return fmt.Errorf("clearing the edits: %w", err)
	}
	_ = os.RemoveAll(service.directory)
	if err := os.MkdirAll(service.directory, privateFolder); err != nil {
		return fmt.Errorf("creating %s: %w", service.directory, err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("watching the edited files: %w", err)
	}
	service.watcher = watcher
	go service.watch(watcher)
	return nil
}

// Shutdown stops watching.
//
//wails:ignore
func (service *Service) Shutdown() {
	if service.watcher != nil {
		service.watcher.Close()
	}
}

// Preferences returns the settings of editing.
func (service *Service) Preferences() Preferences {
	return Preferences{
		Editor:       preferences.Text(service.settings, keyEditor, ""),
		UploadOnSave: preferences.Text(service.settings, keyUploadOnSave, UploadAsk, UploadAsk, UploadAlways, UploadNever),
	}
}

// SetPreferences changes the settings of editing.
func (service *Service) SetPreferences(values Preferences) error {
	if err := service.settings.Set(keyEditor, strings.TrimSpace(values.Editor)); err != nil {
		return err
	}
	mode := values.UploadOnSave
	if mode != UploadAlways && mode != UploadNever {
		mode = UploadAsk
	}
	return service.settings.Set(keyUploadOnSave, mode)
}

// Edit downloads a remote file, opens it in the editor and watches it.
func (service *Service) Edit(sessionID string, remotePath string) (domain.RemoteEdit, error) {
	service.mutex.Lock()
	for _, existing := range service.edits {
		if existing.SessionID == sessionID && existing.RemotePath == remotePath {
			result := existing.RemoteEdit
			service.mutex.Unlock()
			return result, service.open(result.LocalPath)
		}
	}
	service.mutex.Unlock()
	localPath := filepath.Join(service.directory, sessionID, filepath.FromSlash(strings.TrimPrefix(remote.Clean(remotePath), "/")))
	if err := os.MkdirAll(filepath.Dir(localPath), privateFolder); err != nil {
		return domain.RemoteEdit{}, fmt.Errorf("creating %s: %w", filepath.Dir(localPath), err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), transferTimeout)
	defer cancel()
	entry, err := service.transfers.Download(ctx, sessionID, remotePath, localPath)
	if err != nil {
		return domain.RemoteEdit{}, err
	}
	connectionID, connectionName := service.transfers.SessionName(sessionID)
	created := &edit{RemoteEdit: domain.RemoteEdit{
		ID: domain.NewIdentifier(), SessionID: sessionID, ConnectionID: connectionID, ConnectionName: connectionName,
		RemotePath: remotePath, LocalPath: localPath, RemoteSize: entry.Size, RemoteModifiedAt: entry.ModifiedAt, OpenedAt: service.now(),
	}}
	_, _ = service.database.Exec(`INSERT INTO remote_edits (id, connection_id, session_id, remote_path, local_path, remote_size, remote_modified_at, opened_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (session_id, remote_path) DO NOTHING`,
		created.ID, connectionID, sessionID, remotePath, localPath, entry.Size, database.FormatTime(entry.ModifiedAt), database.FormatTime(created.OpenedAt))
	result := created.RemoteEdit
	service.mutex.Lock()
	service.edits[created.ID] = created
	service.mutex.Unlock()
	service.addWatch(filepath.Dir(localPath))
	service.changed()
	return result, service.open(localPath)
}

// Edits returns the files being watched.
func (service *Service) Edits() []domain.RemoteEdit {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	result := make([]domain.RemoteEdit, 0, len(service.edits))
	for _, current := range service.edits {
		result = append(result, current.RemoteEdit)
	}
	return result
}

// Upload sends the local copy now.
func (service *Service) Upload(editID string) error {
	service.mutex.Lock()
	current, found := service.edits[editID]
	service.mutex.Unlock()
	if !found {
		return failures.New(failures.KindNotFound, "This file is no longer open for editing")
	}
	return service.upload(current, true)
}

// Stop stops watching a file and removes its local copy.
func (service *Service) StopEdit(editID string) error {
	service.mutex.Lock()
	current, found := service.edits[editID]
	delete(service.edits, editID)
	service.mutex.Unlock()
	if !found {
		return nil
	}
	service.removeWatch(filepath.Dir(current.LocalPath))
	_ = os.Remove(current.LocalPath)
	_, _ = service.database.Exec(`DELETE FROM remote_edits WHERE id = ?`, editID)
	service.changed()
	return nil
}

// StopSession stops watching the files of a closed session.
//
//wails:ignore
func (service *Service) StopSession(sessionID string) {
	for _, current := range service.Edits() {
		if current.SessionID == sessionID {
			_ = service.StopEdit(current.ID)
		}
	}
}

// UnsavedCount counts the files of a session changed since their upload.
//
//wails:ignore
func (service *Service) UnsavedCount(sessionID string) int {
	count := 0
	for _, current := range service.Edits() {
		if current.SessionID == sessionID && current.Unsaved {
			count++
		}
	}
	return count
}

func (service *Service) watch(watcher *fsnotify.Watcher) {
	for {
		select {
		case event, open := <-watcher.Events:
			if !open {
				return
			}
			if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) != 0 {
				service.saved(event.Name)
			}
		case _, open := <-watcher.Errors:
			if !open {
				return
			}
		}
	}
}

// saved schedules the upload of a saved file; editors that save in several
// steps send several events.
func (service *Service) saved(path string) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	for _, current := range service.edits {
		if current.LocalPath != path {
			continue
		}
		current.Unsaved = true
		if current.timer != nil {
			current.timer.Stop()
		}
		target := current
		current.timer = time.AfterFunc(saveDebounce, func() { _ = service.upload(target, false) })
	}
	go service.changed()
}

func (service *Service) upload(current *edit, explicit bool) error {
	current.uploading.Lock()
	defer current.uploading.Unlock()
	mode := service.Preferences().UploadOnSave
	service.mutex.Lock()
	decision := current.decision
	service.mutex.Unlock()
	if !explicit {
		if mode == UploadNever || decision == domain.ChoiceUploadNever {
			return nil
		}
		if mode == UploadAsk && decision == "" {
			answer, err := service.prompts.Ask(context.Background(), domain.Prompt{
				Kind: domain.PromptUploadOnSave, SessionID: current.SessionID,
				Title:   "Upload " + filepath.Base(current.LocalPath) + "?",
				Message: "You saved the file. Upload it to " + current.ConnectionName + " now?",
				Details: map[string]string{"remotePath": current.RemotePath, "connectionName": current.ConnectionName},
				Choices: []string{domain.ChoiceUploadNever, domain.ChoiceUploadOnce, domain.ChoiceUploadAlways},
			})
			if err != nil {
				return err
			}
			switch answer.Choice {
			case domain.ChoiceUploadNever, domain.ChoiceCancel:
				service.setDecision(current, domain.ChoiceUploadNever)
				return nil
			case domain.ChoiceUploadAlways:
				service.setDecision(current, domain.ChoiceUploadAlways)
			}
		}
	}
	destination, err := service.checkRemote(current)
	if err != nil || destination == "" {
		service.setFailure(current, err)
		return err
	}
	service.setUploading(current, true)
	ctx, cancel := context.WithTimeout(context.Background(), transferTimeout)
	defer cancel()
	err = service.transfers.Upload(ctx, current.SessionID, current.LocalPath, destination)
	service.setUploading(current, false)
	if err != nil {
		service.setFailure(current, err)
		return err
	}
	if entry, statErr := service.transfers.Stat(current.SessionID, current.RemotePath); statErr == nil && destination == current.RemotePath {
		service.mutex.Lock()
		current.RemoteSize, current.RemoteModifiedAt = entry.Size, entry.ModifiedAt
		service.mutex.Unlock()
	}
	uploadedAt := service.now()
	service.mutex.Lock()
	current.LastUploadedAt = uploadedAt
	current.Unsaved = false
	current.Failure = ""
	service.mutex.Unlock()
	_, _ = service.database.Exec(`UPDATE remote_edits SET last_uploaded_at = ? WHERE id = ?`, database.FormatTime(uploadedAt), current.ID)
	service.changed()
	return nil
}

// checkRemote compares the remote file with what was downloaded. When
// somebody else changed it, the user chooses; it returns where to upload,
// empty to cancel.
func (service *Service) checkRemote(current *edit) (string, error) {
	entry, err := service.transfers.Stat(current.SessionID, current.RemotePath)
	if err != nil {
		if failures.Is(err, failures.KindNotFound) {
			return current.RemotePath, nil
		}
		return "", err
	}
	service.mutex.Lock()
	unchanged := entry.Size == current.RemoteSize && entry.ModifiedAt.Equal(current.RemoteModifiedAt)
	service.mutex.Unlock()
	if unchanged {
		return current.RemotePath, nil
	}
	answer, err := service.prompts.Ask(context.Background(), domain.Prompt{
		Kind: domain.PromptRemoteChanged, SessionID: current.SessionID,
		Title:   filepath.Base(current.RemotePath) + " changed on the server",
		Message: "Somebody changed the file on " + current.ConnectionName + " since you opened it.",
		Details: map[string]string{
			"remotePath": current.RemotePath, "remoteSize": fmt.Sprint(entry.Size), "remoteModified": entry.ModifiedAt.Format(time.RFC3339),
			"openedSize": fmt.Sprint(current.RemoteSize), "openedModified": current.RemoteModifiedAt.Format(time.RFC3339),
		},
		Choices: []string{domain.ChoiceCancel, domain.ChoiceKeepMineAsCopy, domain.ChoiceOverwrite},
	})
	if err != nil {
		return "", err
	}
	switch answer.Choice {
	case domain.ChoiceOverwrite:
		return current.RemotePath, nil
	case domain.ChoiceKeepMineAsCopy:
		for number := 2; ; number++ {
			candidate := remote.Join(remote.Parent(current.RemotePath), remote.KeepBothName(remote.Base(current.RemotePath), number))
			if _, statErr := service.transfers.Stat(current.SessionID, candidate); statErr != nil {
				return candidate, nil
			}
		}
	}
	return "", nil
}

func (service *Service) setDecision(current *edit, decision string) {
	service.mutex.Lock()
	current.decision = decision
	service.mutex.Unlock()
}

func (service *Service) setUploading(current *edit, uploading bool) {
	service.mutex.Lock()
	current.Uploading = uploading
	service.mutex.Unlock()
	service.changed()
}

func (service *Service) setFailure(current *edit, err error) {
	if err == nil {
		return
	}
	service.mutex.Lock()
	current.Failure = failures.MessageOf(err)
	service.mutex.Unlock()
	service.changed()
}

// open opens a file in the chosen editor, or the default application.
func (service *Service) open(path string) error {
	editor := service.Preferences().Editor
	var command *exec.Cmd
	switch {
	case editor == "" && runtime.GOOS == "darwin":
		command = exec.Command("/usr/bin/open", path)
	case editor == "" && runtime.GOOS == "windows":
		command = exec.Command("cmd", "/c", "start", "", path)
	case editor == "":
		command = exec.Command("xdg-open", path)
	case runtime.GOOS == "darwin" && strings.HasSuffix(strings.TrimRight(editor, "/"), ".app"):
		command = exec.Command("/usr/bin/open", "-a", editor, path)
	default:
		fields := strings.Fields(editor)
		command = exec.Command(fields[0], append(fields[1:], path)...)
	}
	if err := command.Start(); err != nil {
		return failures.Wrap(failures.KindNotFound, "Could not open the editor "+editor, err)
	}
	go func() { _ = command.Wait() }()
	return nil
}

func (service *Service) addWatch(folder string) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.watched[folder]++
	if service.watched[folder] == 1 && service.watcher != nil {
		_ = service.watcher.Add(folder)
	}
}

func (service *Service) removeWatch(folder string) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.watched[folder]--
	if service.watched[folder] <= 0 {
		delete(service.watched, folder)
		if service.watcher != nil {
			_ = service.watcher.Remove(folder)
		}
	}
}

func (service *Service) changed() {
	service.publisher.Publish(domain.EventEditsChanged, domain.EditsChangedEvent{})
}
