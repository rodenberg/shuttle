// Package compare compares a local and a remote folder recursively, and
// turns the selected differences into one transfer batch. It never syncs
// both ways and never changes anything before the user presses the button.
package compare

import (
	"context"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/failures"
)

// Row actions.
const (
	ActionNew             = "new"
	ActionChanged         = "changed"
	ActionOnlyDestination = "onlyDestination"
	ActionSame            = "same"
)

// What counts as different.
const (
	CriterionSizeOrDate = "sizeOrDate"
	CriterionSize       = "size"
	CriterionChecksum   = "checksum"
)

const (
	compareTimeout      = 30 * time.Minute
	dateTolerance       = 2 * time.Second
	minuteDateTolerance = 60 * time.Second
	progressEvery       = 200
	keptComparisons     = 5
)

// Ports are what comparing needs, wired in src/app.
type Ports interface {
	// Open returns a connection for walking a session, and what releases it.
	Open(ctx context.Context, sessionID string) (remote.FileSystem, func(), error)
	// Queue queues files in one batch and returns it.
	Queue(sessionID string, direction string, pairs [][2]string) (string, error)
	// Delete removes entries of a session or, for "local", moves them to the
	// Trash; it returns the operation.
	Delete(sessionID string, paths []string) (string, error)
}

// Options of a comparison.
type Options struct {
	// Direction is upload (local to remote) or download.
	Direction string `json:"direction"`
	Criterion string `json:"criterion"`
	// SkipPatterns are names left out, as for uploads.
	SkipPatterns []string `json:"skipPatterns"`
}

// Side is one side of a row.
type Side struct {
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
	Present    bool      `json:"present"`
}

// Row is one file of a comparison.
type Row struct {
	RelativePath string `json:"relativePath"`
	Local        Side   `json:"local"`
	Remote       Side   `json:"remote"`
	Action       string `json:"action"`
}

// Comparison is the result shown in the dialog.
type Comparison struct {
	ID                   string  `json:"id"`
	SessionID            string  `json:"sessionId"`
	LocalRoot            string  `json:"localRoot"`
	RemoteRoot           string  `json:"remoteRoot"`
	Options              Options `json:"options"`
	Rows                 []Row   `json:"rows"`
	Compared             int     `json:"compared"`
	DurationMilliseconds int64   `json:"durationMilliseconds"`
}

// ApplyResult tells what Apply started.
type ApplyResult struct {
	BatchID     string `json:"batchId"`
	Queued      int    `json:"queued"`
	OperationID string `json:"operationId"`
	Deleted     int    `json:"deleted"`
}

// Service compares folders.
type Service struct {
	ports     Ports
	publisher eventbus.Publisher
	now       func() time.Time

	mutex       sync.Mutex
	comparisons map[string]Comparison
	order       []string
}

// NewService returns the compare service.
func NewService(ports Ports, publisher eventbus.Publisher) *Service {
	return &Service{ports: ports, publisher: publisher, now: time.Now, comparisons: map[string]Comparison{}}
}

type file struct {
	size     int64
	modified time.Time
	etag     string
}

// Compare walks both folders and returns every file with its action.
func (service *Service) Compare(sessionID string, localRoot string, remoteRoot string, options Options) (Comparison, error) {
	if options.Direction != domain.DirectionDownload {
		options.Direction = domain.DirectionUpload
	}
	if options.Criterion == "" {
		options.Criterion = CriterionSizeOrDate
	}
	started := service.now()
	operationID := domain.NewIdentifier()
	ctx, cancel := context.WithTimeout(context.Background(), compareTimeout)
	defer cancel()
	progress := func(done int, finished bool) {
		service.publisher.Publish(domain.EventOperationProgress, domain.OperationProgressEvent{OperationID: operationID, SessionID: sessionID, Title: "Comparing the folders", Done: done, Finished: finished})
	}
	progress(0, false)
	defer progress(0, true)

	localFiles, err := walkLocal(localRoot, options.SkipPatterns)
	if err != nil {
		return Comparison{}, err
	}
	fileSystem, release, err := service.ports.Open(ctx, sessionID)
	if err != nil {
		return Comparison{}, err
	}
	defer release()
	remoteFiles := map[string]file{}
	err = remote.Walk(ctx, fileSystem, remoteRoot, func(entry domain.Entry) (bool, error) {
		relative, inside := remote.Relative(remoteRoot, entry.Path)
		if !inside || matches(entry.Name, options.SkipPatterns) {
			return false, nil
		}
		if entry.Kind == domain.EntryFile {
			remoteFiles[relative] = file{size: entry.Size, modified: entry.ModifiedAt, etag: entry.ETag}
			if len(remoteFiles)%progressEvery == 0 {
				progress(len(remoteFiles), false)
			}
		}
		return entry.Kind == domain.EntryFolder, nil
	})
	if err != nil && !failures.Is(err, failures.KindNotFound) {
		return Comparison{}, err
	}
	tolerance := dateTolerance
	if fileSystem.Capabilities().MinutePrecision {
		tolerance = minuteDateTolerance
	}
	rows := Rows(localFiles, remoteFiles, options, tolerance)
	comparison := Comparison{
		ID: domain.NewIdentifier(), SessionID: sessionID, LocalRoot: localRoot, RemoteRoot: remoteRoot, Options: options,
		Rows: rows, Compared: len(rows), DurationMilliseconds: service.now().Sub(started).Milliseconds(),
	}
	service.keep(comparison)
	return comparison, nil
}

// Rows compares two sets of files, keyed by relative path with slashes.
func Rows(localFiles map[string]file, remoteFiles map[string]file, options Options, tolerance time.Duration) []Row {
	source, destination := localFiles, remoteFiles
	if options.Direction == domain.DirectionDownload {
		source, destination = remoteFiles, localFiles
	}
	paths := map[string]bool{}
	for path := range localFiles {
		paths[path] = true
	}
	for path := range remoteFiles {
		paths[path] = true
	}
	rows := make([]Row, 0, len(paths))
	for path := range paths {
		localFile, inLocal := localFiles[path]
		remoteFile, inRemote := remoteFiles[path]
		sourceFile, inSource := source[path]
		destinationFile, inDestination := destination[path]
		row := Row{
			RelativePath: path,
			Local:        Side{Size: localFile.size, ModifiedAt: localFile.modified, Present: inLocal},
			Remote:       Side{Size: remoteFile.size, ModifiedAt: remoteFile.modified, Present: inRemote},
		}
		switch {
		case inSource && !inDestination:
			row.Action = ActionNew
		case !inSource && inDestination:
			row.Action = ActionOnlyDestination
		case differs(sourceFile, destinationFile, options.Criterion, tolerance):
			row.Action = ActionChanged
		default:
			row.Action = ActionSame
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(first, second int) bool { return rows[first].RelativePath < rows[second].RelativePath })
	return rows
}

func differs(source file, destination file, criterion string, tolerance time.Duration) bool {
	if source.size != destination.size {
		return true
	}
	switch criterion {
	case CriterionSize:
		return false
	case CriterionChecksum:
		if source.etag != "" && destination.etag != "" {
			return !strings.EqualFold(strings.Trim(source.etag, `"`), strings.Trim(destination.etag, `"`))
		}
	}
	return source.modified.After(destination.modified.Add(tolerance))
}

// Apply queues the selected rows as one batch and, when asked, deletes the
// selected files that are only on the destination.
func (service *Service) Apply(comparisonID string, selected []string, deleteOnlyDestination bool) (ApplyResult, error) {
	service.mutex.Lock()
	comparison, found := service.comparisons[comparisonID]
	service.mutex.Unlock()
	if !found {
		return ApplyResult{}, failures.New(failures.KindNotFound, "Compare the folders again")
	}
	chosen := map[string]bool{}
	for _, path := range selected {
		chosen[path] = true
	}
	pairs := [][2]string{}
	deletions := []string{}
	for _, row := range comparison.Rows {
		if !chosen[row.RelativePath] {
			continue
		}
		localPath := filepath.Join(comparison.LocalRoot, filepath.FromSlash(row.RelativePath))
		remotePath := remote.Join(comparison.RemoteRoot, row.RelativePath)
		switch row.Action {
		case ActionNew, ActionChanged:
			if comparison.Options.Direction == domain.DirectionUpload {
				pairs = append(pairs, [2]string{localPath, remotePath})
			} else {
				pairs = append(pairs, [2]string{remotePath, localPath})
			}
		case ActionOnlyDestination:
			if deleteOnlyDestination {
				if comparison.Options.Direction == domain.DirectionUpload {
					deletions = append(deletions, remotePath)
				} else {
					deletions = append(deletions, localPath)
				}
			}
		}
	}
	result := ApplyResult{Queued: len(pairs), Deleted: len(deletions)}
	if len(pairs) > 0 {
		batchID, err := service.ports.Queue(comparison.SessionID, comparison.Options.Direction, pairs)
		if err != nil {
			return ApplyResult{}, err
		}
		result.BatchID = batchID
	}
	if len(deletions) > 0 {
		target := comparison.SessionID
		if comparison.Options.Direction == domain.DirectionDownload {
			target = "local"
		}
		operationID, err := service.ports.Delete(target, deletions)
		if err != nil {
			return result, err
		}
		result.OperationID = operationID
	}
	return result, nil
}

func (service *Service) keep(comparison Comparison) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.comparisons[comparison.ID] = comparison
	service.order = append(service.order, comparison.ID)
	for len(service.order) > keptComparisons {
		delete(service.comparisons, service.order[0])
		service.order = service.order[1:]
	}
}

func walkLocal(root string, skip []string) (map[string]file, error) {
	files := map[string]file{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return failures.Wrap(failures.KindNotFound, root+" cannot be read", err)
			}
			return nil
		}
		if path != root && matches(entry.Name(), skip) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		information, infoErr := entry.Info()
		if infoErr != nil {
			return nil
		}
		relative, relativeErr := filepath.Rel(root, path)
		if relativeErr != nil {
			return nil
		}
		files[filepath.ToSlash(relative)] = file{size: information.Size(), modified: information.ModTime()}
		return nil
	})
	return files, err
}

func matches(name string, patterns []string) bool {
	for _, pattern := range patterns {
		if matched, err := filepath.Match(pattern, name); err == nil && matched {
			return true
		}
	}
	return false
}
