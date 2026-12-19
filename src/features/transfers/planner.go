package transfers

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// planTimeout bounds the walk of the folders of one batch.
const planTimeout = 30 * time.Minute

// Pair is one file to move, given explicitly (editing, sync).
type Pair struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

// UploadRequest uploads local files and folders into a remote folder.
type UploadRequest struct {
	SessionID    string   `json:"sessionId"`
	LocalPaths   []string `json:"localPaths"`
	RemoteFolder string   `json:"remoteFolder"`
	Origin       string   `json:"origin"`
}

// DownloadTarget is a remote entry to download.
type DownloadTarget struct {
	Path     string `json:"path"`
	IsFolder bool   `json:"isFolder"`
}

// DownloadRequest downloads remote files and folders into a local folder.
type DownloadRequest struct {
	SessionID   string           `json:"sessionId"`
	Targets     []DownloadTarget `json:"targets"`
	LocalFolder string           `json:"localFolder"`
	Origin      string           `json:"origin"`
}

// CopyRequest copies between two sessions.
type CopyRequest struct {
	SourceSessionID      string           `json:"sourceSessionId"`
	Targets              []DownloadTarget `json:"targets"`
	DestinationSessionID string           `json:"destinationSessionId"`
	DestinationFolder    string           `json:"destinationFolder"`
	Origin               string           `json:"origin"`
}

// PairsRequest queues explicit pairs with a policy, for editing and sync.
type PairsRequest struct {
	SessionID string `json:"sessionId"`
	Direction string `json:"direction"`
	Pairs     []Pair `json:"pairs"`
	Origin    string `json:"origin"`
	// Policy overrides the setting of the direction when set.
	Policy string `json:"policy"`
}

// Upload queues local files and folders. Folders are walked in the
// background and their files queued as they are found, so the first ones
// start right away. It returns the batch.
func (service *Service) Upload(request UploadRequest) (string, error) {
	if len(request.LocalPaths) == 0 {
		return "", failures.New(failures.KindInvalidInput, "Nothing to upload")
	}
	created, err := service.newBatch(request.SessionID, LocalSessionID, domain.DirectionUpload, filepath.Dir(request.LocalPaths[0]), request.RemoteFolder, request.Origin, "")
	if err != nil {
		return "", err
	}
	go service.planUpload(created, request)
	return created.ID, nil
}

// Download queues remote files and folders.
func (service *Service) Download(request DownloadRequest) (string, error) {
	if len(request.Targets) == 0 {
		return "", failures.New(failures.KindInvalidInput, "Nothing to download")
	}
	created, err := service.newBatch(request.SessionID, request.SessionID, domain.DirectionDownload, remote.Parent(request.Targets[0].Path), request.LocalFolder, request.Origin, "")
	if err != nil {
		return "", err
	}
	go service.planRemote(created, request.SessionID, created.ConnectionID, request.Targets, request.LocalFolder, true)
	return created.ID, nil
}

// Copy queues a copy between two sessions: on the server when it is the
// same one, otherwise through this computer.
func (service *Service) Copy(request CopyRequest) (string, error) {
	if len(request.Targets) == 0 {
		return "", failures.New(failures.KindInvalidInput, "Nothing to copy")
	}
	created, err := service.newBatch(request.DestinationSessionID, request.SourceSessionID, domain.DirectionCopy, remote.Parent(request.Targets[0].Path), request.DestinationFolder, request.Origin, "")
	if err != nil {
		return "", err
	}
	go service.planRemote(created, request.SourceSessionID, created.SourceConnectionID, request.Targets, request.DestinationFolder, false)
	return created.ID, nil
}

// QueuePairs queues explicit files, for editing and sync. It returns the
// batch and the transfers in the order of the pairs.
func (service *Service) QueuePairs(request PairsRequest) (string, []string, error) {
	if len(request.Pairs) == 0 {
		return "", nil, failures.New(failures.KindInvalidInput, "Nothing to transfer")
	}
	sourceSession := LocalSessionID
	if request.Direction == domain.DirectionDownload {
		sourceSession = request.SessionID
	}
	created, err := service.newBatch(request.SessionID, sourceSession, request.Direction, "", "", request.Origin, request.Policy)
	if err != nil {
		return "", nil, err
	}
	identifiers := []string{}
	for _, pair := range request.Pairs {
		local, remotePath := pair.Source, pair.Destination
		if request.Direction == domain.DirectionDownload {
			local, remotePath = pair.Destination, pair.Source
		}
		identifier, err := service.queue(created, local, remotePath, -1, time.Time{})
		if err != nil {
			return created.ID, identifiers, err
		}
		identifiers = append(identifiers, identifier)
	}
	service.publishSummary()
	service.signal()
	return created.ID, identifiers, nil
}

func (service *Service) newBatch(sessionID string, sourceSessionID string, direction string, sourceRoot string, destinationRoot string, origin string, policy string) (batch, error) {
	target, err := service.dependencies.Sessions.TargetOf(sessionID)
	if err != nil {
		return batch{}, err
	}
	sourceConnectionID := ""
	if sourceSessionID != LocalSessionID && sourceSessionID != sessionID {
		sourceTarget, err := service.dependencies.Sessions.TargetOf(sourceSessionID)
		if err != nil {
			return batch{}, err
		}
		sourceConnectionID = sourceTarget.ConnectionID
	} else if sourceSessionID == sessionID {
		sourceConnectionID = target.ConnectionID
	}
	values := service.preferences()
	if policy == "" {
		policy = values.UploadConflict
		if direction == domain.DirectionDownload {
			policy = values.DownloadConflict
		}
	}
	if origin == "" {
		origin = domain.OriginCommand
	}
	created := batch{
		ID:                 domain.NewIdentifier(),
		ConnectionID:       target.ConnectionID,
		SessionID:          sessionID,
		SourceConnectionID: sourceConnectionID,
		SourceSessionID:    sourceSessionID,
		ConnectionName:     target.ConnectionName,
		Direction:          direction,
		SourceRoot:         sourceRoot,
		DestinationRoot:    destinationRoot,
		Origin:             origin,
		ConflictPolicy:     validPolicy(policy, domain.ConflictAsk),
		CreatedAt:          service.now(),
	}
	if err := service.repository.saveBatch(created); err != nil {
		return batch{}, err
	}
	service.mutex.Lock()
	service.planning[created.ID]++
	service.mutex.Unlock()
	return created, nil
}

// queue adds one file; a size of -1 is read when the transfer starts.
func (service *Service) queue(owner batch, localPath string, remotePath string, size int64, modified time.Time) (string, error) {
	identifier := domain.NewIdentifier()
	err := service.repository.insert(row{
		Transfer: domain.Transfer{
			ID: identifier, BatchID: owner.ID, LocalPath: localPath, RemotePath: remotePath,
			SizeBytes: max(size, 0), Status: domain.TransferQueued, QueuedAt: service.now(),
		},
		SourceModifiedAt: modified,
	})
	if err != nil {
		return "", err
	}
	service.signal()
	return identifier, nil
}

func (service *Service) planDone(batchID string) {
	service.mutex.Lock()
	service.planning[batchID]--
	if service.planning[batchID] <= 0 {
		delete(service.planning, batchID)
	}
	service.mutex.Unlock()
	service.publishSummary()
	service.checkBatch(batchID)
}

func (service *Service) planUpload(owner batch, request UploadRequest) {
	defer service.planDone(owner.ID)
	skip := service.preferences().SkipPatterns
	emptyFolders := []string{}
	for _, localPath := range request.LocalPaths {
		information, err := os.Stat(localPath)
		if err != nil {
			continue
		}
		destination := remote.Join(request.RemoteFolder, filepath.Base(localPath))
		if !information.IsDir() {
			_, _ = service.queue(owner, localPath, destination, information.Size(), information.ModTime())
			continue
		}
		root := localPath
		_ = filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if current != root && matchesAny(entry.Name(), skip) {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			relative, relativeErr := filepath.Rel(root, current)
			if relativeErr != nil {
				return nil
			}
			target := remote.Join(destination, filepath.ToSlash(relative))
			if entry.Type()&fs.ModeSymlink != 0 {
				resolved, resolveErr := filepath.EvalSymlinks(current)
				if resolveErr != nil || !insideFolder(root, resolved) {
					return nil
				}
				resolvedInformation, statErr := os.Stat(resolved)
				if statErr != nil || resolvedInformation.IsDir() {
					return nil
				}
				_, _ = service.queue(owner, current, target, resolvedInformation.Size(), resolvedInformation.ModTime())
				return nil
			}
			if entry.IsDir() {
				if isEmptyFolder(current) {
					emptyFolders = append(emptyFolders, target)
				}
				return nil
			}
			information, infoErr := entry.Info()
			if infoErr != nil {
				return nil
			}
			_, _ = service.queue(owner, current, target, information.Size(), information.ModTime())
			return nil
		})
	}
	service.makeFolders(owner.SessionID, owner.ConnectionID, emptyFolders)
}

// planRemote walks remote entries of a download or a copy.
func (service *Service) planRemote(owner batch, sourceSessionID string, sourceConnectionID string, targets []DownloadTarget, destinationFolder string, toLocal bool) {
	defer service.planDone(owner.ID)
	ctx, cancel := context.WithTimeout(context.Background(), planTimeout)
	defer cancel()
	join := func(folder string, relative string) string {
		if toLocal {
			return filepath.Join(folder, filepath.FromSlash(relative))
		}
		return remote.Join(folder, relative)
	}
	pair := func(source string, destination string, size int64, modified time.Time) {
		if toLocal {
			_, _ = service.queue(owner, destination, source, size, modified)
		} else {
			_, _ = service.queue(owner, source, destination, size, modified)
		}
	}
	var fileSystem remote.FileSystem
	emptyFolders := []string{}
	for _, target := range targets {
		destination := join(destinationFolder, remote.Base(target.Path))
		if !target.IsFolder {
			pair(target.Path, destination, -1, time.Time{})
			continue
		}
		if fileSystem == nil {
			acquired, err := service.pool.acquire(ctx, sourceSessionID, sourceConnectionID)
			if err != nil {
				return
			}
			fileSystem = acquired
			defer func() { service.pool.release(sourceSessionID, sourceConnectionID, fileSystem, true) }()
		}
		empty := true
		_ = remote.Walk(ctx, fileSystem, target.Path, func(entry domain.Entry) (bool, error) {
			empty = false
			relative, inside := remote.Relative(target.Path, entry.Path)
			if !inside {
				return false, nil
			}
			switch entry.Kind {
			case domain.EntryFolder:
				return true, nil
			case domain.EntryFile:
				pair(entry.Path, join(destination, relative), entry.Size, entry.ModifiedAt)
			}
			return false, nil
		})
		if empty {
			emptyFolders = append(emptyFolders, destination)
		}
	}
	if toLocal {
		for _, folder := range emptyFolders {
			_ = os.MkdirAll(folder, 0o755)
		}
		return
	}
	service.makeFolders(owner.SessionID, owner.ConnectionID, emptyFolders)
}

func (service *Service) makeFolders(sessionID string, connectionID string, folders []string) {
	if len(folders) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), planTimeout)
	defer cancel()
	fileSystem, err := service.pool.acquire(ctx, sessionID, connectionID)
	if err != nil {
		return
	}
	for _, folder := range folders {
		_ = fileSystem.MakeFolder(ctx, folder)
		service.folderChanged(sessionID, remote.Parent(folder))
	}
	service.pool.release(sessionID, connectionID, fileSystem, true)
}

func matchesAny(name string, patterns []string) bool {
	for _, pattern := range patterns {
		if matched, err := filepath.Match(pattern, name); err == nil && matched {
			return true
		}
	}
	return false
}

func insideFolder(root string, target string) bool {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		resolvedRoot = root
	}
	relative, err := filepath.Rel(resolvedRoot, target)
	return err == nil && !strings.HasPrefix(relative, "..")
}

func isEmptyFolder(path string) bool {
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) == 0
}
