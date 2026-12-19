package transfers

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// destinationCache holds the listings of the destination folders of a
// batch, so a batch of 1,000 files checks for existing files with one
// listing per folder rather than one request per file.
type destinationCache struct {
	mutex   sync.Mutex
	folders map[string]map[string]domain.Entry
}

func (service *Service) cacheOf(batchID string) *destinationCache {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	cache, found := service.listings[batchID]
	if !found {
		cache = &destinationCache{folders: map[string]map[string]domain.Entry{}}
		service.listings[batchID] = cache
	}
	return cache
}

// existing returns the entry already at a destination path, if any.
func (service *Service) existing(ctx context.Context, owner batch, destination *side) (domain.Entry, bool, error) {
	folder := parentOf(destination)
	name := baseOf(destination)
	cache := service.cacheOf(owner.ID)
	cache.mutex.Lock()
	entries, listed := cache.folders[folder]
	cache.mutex.Unlock()
	if !listed {
		listing, err := remote.ListAll(ctx, destination.fileSystem, folder)
		if failures.Is(err, failures.KindNotFound) {
			listing, err = []domain.Entry{}, nil
		}
		if err != nil {
			entry, statErr := destination.fileSystem.Stat(ctx, destination.path)
			if statErr != nil {
				return domain.Entry{}, false, nil
			}
			return entry, true, nil
		}
		entries = map[string]domain.Entry{}
		for _, entry := range listing {
			entries[strings.ToLower(entry.Name)] = entry
		}
		cache.mutex.Lock()
		cache.folders[folder] = entries
		cache.mutex.Unlock()
	}
	entry, found := entries[strings.ToLower(name)]
	if !found {
		return domain.Entry{}, false, nil
	}
	if entry.Name != name && !destination.local {
		// A different case on a case-sensitive server is another file.
		return domain.Entry{}, false, nil
	}
	return entry, true, nil
}

// rememberDestination adds a written file to the cache, so the next file
// of the same name in the batch sees it.
func (service *Service) rememberDestination(owner batch, destination *side) {
	cache := service.cacheOf(owner.ID)
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	if entries, listed := cache.folders[parentOf(destination)]; listed {
		entries[strings.ToLower(baseOf(destination))] = domain.Entry{Name: baseOf(destination), Path: destination.path, Kind: domain.EntryFile}
	}
}

// resolveConflict decides what to do when the destination exists. It
// returns the action and the path to write, which changes for keep both.
func (service *Service) resolveConflict(ctx context.Context, owner batch, value row, source domain.Entry, destination *side) (string, string, error) {
	existing, found, err := service.existing(ctx, owner, destination)
	if err != nil || !found {
		return actionWrite, destination.path, err
	}
	if existing.IsFolder() {
		return "", "", failures.New(failures.KindConflict, fmt.Sprintf("A folder named %s is in the way", existing.Name))
	}
	minutePrecision := destination.fileSystem.Capabilities().MinutePrecision
	current, _ := service.repository.batch(owner.ID)
	policy := owner.ConflictPolicy
	if current.ConflictDecision != "" {
		policy = current.ConflictDecision
	}
	action := decide(policy, source, existing, minutePrecision)
	if action == actionAsk {
		action, err = service.ask(ctx, owner, value, source, existing, destination, minutePrecision)
		if err != nil {
			return "", "", err
		}
	}
	if action == actionKeepBoth {
		return actionKeepBoth, service.keepBothPath(ctx, owner, destination), nil
	}
	return action, destination.path, nil
}

// ask shows the conflict prompt, one at a time per batch; an answer for
// the whole batch is kept on it.
func (service *Service) ask(ctx context.Context, owner batch, value row, source domain.Entry, existing domain.Entry, destination *side, minutePrecision bool) (string, error) {
	service.mutex.Lock()
	lock, found := service.askMutexes[owner.ID]
	if !found {
		lock = &sync.Mutex{}
		service.askMutexes[owner.ID] = lock
	}
	service.mutex.Unlock()
	lock.Lock()
	defer lock.Unlock()
	if current, err := service.repository.batch(owner.ID); err == nil && current.ConflictDecision != "" {
		return decide(current.ConflictDecision, source, existing, minutePrecision), nil
	}
	counts, _ := service.repository.batchCounts(owner.ID)
	remaining := max(0, counts[domain.TransferQueued]+counts[domain.TransferActive]-1)
	choices := []string{domain.ConflictOverwrite, domain.ConflictKeepBoth, domain.ConflictSkip}
	if existing.Size < source.Size {
		choices = []string{domain.ConflictOverwrite, domain.ConflictResume, domain.ConflictKeepBoth, domain.ConflictSkip}
	}
	prompt := domain.Prompt{
		Kind:      domain.PromptConflict,
		SessionID: owner.SessionID,
		Title:     existing.Name + " already exists",
		Message:   "Choose what to do with the file at the destination.",
		Details: map[string]string{
			"name":                destination.path,
			"connectionName":      owner.ConnectionName,
			"direction":           owner.Direction,
			"sourceSize":          fmt.Sprint(source.Size),
			"sourceModified":      source.ModifiedAt.Format("2006-01-02T15:04:05Z07:00"),
			"destinationSize":     fmt.Sprint(existing.Size),
			"destinationModified": existing.ModifiedAt.Format("2006-01-02T15:04:05Z07:00"),
			"newer":               newer(source, existing, minutePrecision),
		},
		Choices:   append(choices, domain.ChoiceCancel),
		Remaining: remaining,
	}
	answer, err := service.dependencies.Prompts.Ask(ctx, prompt)
	if err != nil {
		return "", err
	}
	if answer.Choice == domain.ChoiceCancel {
		go service.cancelBatch(owner.ID, value.ID)
		return "", failures.New(failures.KindCanceled, "The batch was canceled")
	}
	action := actionOfChoice(answer.Choice)
	if action == "" {
		return "", failures.New(failures.KindInvalidInput, "Unknown answer "+answer.Choice)
	}
	if answer.ApplyToAll {
		_ = service.repository.setDecision(owner.ID, answer.Choice)
	}
	return action, nil
}

// cancelBatch cancels the unfinished transfers of a batch but one.
func (service *Service) cancelBatch(batchID string, except string) {
	unfinished, err := service.repository.list([]string{domain.TransferQueued, domain.TransferActive, domain.TransferPaused}, 0, false)
	if err != nil {
		return
	}
	for _, candidate := range unfinished {
		if candidate.BatchID == batchID && candidate.ID != except {
			_ = service.Cancel(candidate.ID)
		}
	}
}

func (service *Service) keepBothPath(ctx context.Context, owner batch, destination *side) string {
	folder := parentOf(destination)
	name := baseOf(destination)
	for number := 2; ; number++ {
		candidate := *destination
		candidate.path = joinOf(destination, folder, remote.KeepBothName(name, number))
		if _, found, _ := service.existing(ctx, owner, &candidate); !found {
			service.rememberDestination(owner, &candidate)
			return candidate.path
		}
	}
}

// ensureFolder creates the destination folder once per batch.
func (service *Service) ensureFolder(ctx context.Context, owner batch, destination *side) error {
	folder := parentOf(destination)
	key := owner.ID + "|" + folder
	service.mutex.Lock()
	done := service.madeFolders[key]
	service.mutex.Unlock()
	if done {
		return nil
	}
	if _, err := destination.fileSystem.Stat(ctx, folder); err != nil {
		if err := destination.fileSystem.MakeFolder(ctx, folder); err != nil && !failures.Is(err, failures.KindConflict) {
			return err
		}
		service.folderChanged(destinationSessionOf(owner), parentFolderOf(destination, folder))
	}
	service.mutex.Lock()
	service.madeFolders[key] = true
	service.mutex.Unlock()
	return nil
}

func baseOf(end *side) string {
	if end.local {
		return filepath.Base(end.path)
	}
	return remote.Base(end.path)
}

func joinOf(end *side, folder string, name string) string {
	if end.local {
		return filepath.Join(folder, name)
	}
	return remote.Join(folder, name)
}

func parentFolderOf(end *side, folder string) string {
	if end.local {
		return filepath.Dir(folder)
	}
	return remote.Parent(folder)
}
