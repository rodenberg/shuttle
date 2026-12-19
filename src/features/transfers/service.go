// Package transfers moves files: it plans batches, keeps the queue in the
// database, schedules workers under the limits, resolves existing files,
// resumes and verifies. A transfer copies between two file systems: the
// local disk and a session, or two sessions.
package transfers

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/local"
	"shuttle/src/shared/eventbus"
	"shuttle/src/shared/preferences"
	"shuttle/src/shared/ratelimit"
)

// LocalSessionID names the local disk, as in the sessions feature.
const LocalSessionID = "local"

// Target is what a session connects to.
type Target struct {
	ConnectionID     string
	ConnectionName   string
	MaximumTransfers int
	// TemporaryName overrides the global setting when set.
	TemporaryName *bool
}

// Sessions is what the engine needs of the sessions feature, wired in
// src/app.
type Sessions interface {
	DialForTransfer(ctx context.Context, sessionID string, connectionID string) (remote.FileSystem, error)
	TargetOf(sessionID string) (Target, error)
	FolderChanged(sessionID string, folder string)
	AddTransferredBytes(sessionID string, uploaded int64, downloaded int64)
	RecentLog(sessionID string, count int) []domain.LogLine
}

// Notifier shows a system notification.
type Notifier interface {
	Notify(kind string, title string, body string, sessionID string)
}

// Dependencies are what the service is built from.
type Dependencies struct {
	Database  *sql.DB
	Sessions  Sessions
	Prompts   remote.Prompter
	Settings  preferences.Store
	Publisher eventbus.Publisher
	Notifier  Notifier
	// KeepAwake keeps the computer awake and returns what releases it.
	KeepAwake func() (func(), error)
}

// Service is the transfer engine and its frontend facade.
type Service struct {
	dependencies Dependencies
	repository   *repository
	pool         *pool
	local        remote.FileSystem
	upload       *ratelimit.Limiter
	download     *ratelimit.Limiter
	now          func() time.Time

	mutex        sync.Mutex
	running      map[string]*activeTransfer
	retryAt      map[string]time.Time
	notified     map[string]bool
	planning     map[string]int
	askMutexes   map[string]*sync.Mutex
	listings     map[string]*destinationCache
	madeFolders  map[string]bool
	restored     int
	releaseAwake func()
	wake         chan struct{}
	stop         context.CancelFunc
	stopped      chan struct{}
	changedTimer map[string]*time.Timer
}

// NewService returns the engine; Start runs it.
func NewService(dependencies Dependencies) *Service {
	service := &Service{
		dependencies: dependencies,
		repository:   &repository{database: dependencies.Database},
		local:        local.New(),
		now:          time.Now,
		running:      map[string]*activeTransfer{},
		retryAt:      map[string]time.Time{},
		notified:     map[string]bool{},
		planning:     map[string]int{},
		askMutexes:   map[string]*sync.Mutex{},
		listings:     map[string]*destinationCache{},
		madeFolders:  map[string]bool{},
		changedTimer: map[string]*time.Timer{},
		wake:         make(chan struct{}, 1),
	}
	service.pool = newPool(service.dialFor)
	values := service.preferences()
	service.upload = ratelimit.New(values.UploadLimit)
	service.download = ratelimit.New(values.DownloadLimit)
	return service
}

func (service *Service) dialFor(ctx context.Context, sessionID string, connectionID string) (remote.FileSystem, error) {
	if sessionID == LocalSessionID {
		return service.local, nil
	}
	return service.dependencies.Sessions.DialForTransfer(ctx, sessionID, connectionID)
}

// Start brings back the queue of last time, paused, cleans old history and
// starts the scheduler.
//
//wails:ignore
func (service *Service) Start() error {
	values := service.preferences()
	if err := service.repository.deleteOlderThan(service.now().AddDate(0, 0, -values.HistoryDays)); err != nil {
		return err
	}
	unfinished := []string{domain.TransferActive, domain.TransferQueued, domain.TransferPaused}
	if values.KeepQueue {
		restored, err := service.repository.updateStatuses(unfinished, domain.TransferPaused)
		if err != nil {
			return err
		}
		service.restored = int(restored)
	} else if err := service.repository.deleteStatuses(unfinished); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(context.Background())
	service.stop = stop
	service.stopped = make(chan struct{})
	go service.loop(ctx)
	return nil
}

// Shutdown pauses the running transfers, keeping what they can resume, and
// closes the connections.
//
//wails:ignore
func (service *Service) Shutdown() {
	service.mutex.Lock()
	running := make([]*activeTransfer, 0, len(service.running))
	for _, active := range service.running {
		running = append(running, active)
	}
	service.mutex.Unlock()
	for _, active := range running {
		active.interrupt(reasonPause)
	}
	const shutdownWait = 5 * time.Second
	deadline := time.Now().Add(shutdownWait)
	for time.Now().Before(deadline) {
		service.mutex.Lock()
		count := len(service.running)
		service.mutex.Unlock()
		if count == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if service.stop != nil {
		service.stop()
		<-service.stopped
	}
	service.pool.closeAll()
	service.setAwake(false)
}

// Preferences returns the settings of the transfers.
func (service *Service) Preferences() Preferences {
	return service.preferences()
}

// SetPreferences changes the settings of the transfers.
func (service *Service) SetPreferences(values Preferences) error {
	if err := writePreferences(service.dependencies.Settings, values); err != nil {
		return err
	}
	applied := service.preferences()
	service.upload.SetRate(applied.UploadLimit)
	service.download.SetRate(applied.DownloadLimit)
	if !applied.KeepAwake {
		service.setAwake(false)
	}
	service.signal()
	return nil
}

// SpeedLimits are the shared limits in bytes per second, zero for none.
type SpeedLimits struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
}

// SetSpeedLimits changes the limits from the transfers panel.
func (service *Service) SetSpeedLimits(limits SpeedLimits) error {
	values := service.preferences()
	values.UploadLimit = max(0, limits.Upload)
	values.DownloadLimit = max(0, limits.Download)
	return service.SetPreferences(values)
}

func (service *Service) preferences() Preferences {
	if service.dependencies.Settings == nil {
		return readPreferences(preferences.Memory{})
	}
	return readPreferences(service.dependencies.Settings)
}

// Transfers returns the transfers of the given statuses. Finished, failed
// and canceled come newest first, the others in queue order.
func (service *Service) Transfers(filter domain.TransferFilter) ([]domain.Transfer, error) {
	newestFirst := false
	for _, status := range filter.Statuses {
		if status == domain.TransferFinished || status == domain.TransferFailed || status == domain.TransferCanceled {
			newestFirst = true
		}
	}
	rows, err := service.repository.list(filter.Statuses, filter.Limit, newestFirst)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Transfer, 0, len(rows))
	service.mutex.Lock()
	for _, value := range rows {
		if active, found := service.running[value.ID]; found {
			value.TransferredBytes = active.transferred.Load()
		}
		result = append(result, value.Transfer)
	}
	service.mutex.Unlock()
	return result, nil
}

// Summary counts the queue.
func (service *Service) Summary() (domain.TransferSummary, error) {
	counts, err := service.repository.counts()
	if err != nil {
		return domain.TransferSummary{}, err
	}
	summary := domain.TransferSummary{
		Active:   counts[domain.TransferActive],
		Queued:   counts[domain.TransferQueued],
		Paused:   counts[domain.TransferPaused],
		Failed:   counts[domain.TransferFailed],
		Finished: counts[domain.TransferFinished],
	}
	service.mutex.Lock()
	summary.Restored = service.restored
	for _, active := range service.running {
		speed := active.speed()
		if active.direction == domain.DirectionDownload {
			summary.DownloadBytesPerSecond += speed
		} else {
			summary.UploadBytesPerSecond += speed
		}
	}
	service.mutex.Unlock()
	return summary, nil
}

// CountForConnection counts the unfinished transfers of a connection, for
// the confirmation of its deletion.
func (service *Service) CountForConnection(connectionID string) (int, error) {
	return service.repository.countForConnection(connectionID)
}

// CancelConnection cancels the unfinished transfers of a deleted
// connection.
//
//wails:ignore
func (service *Service) CancelConnection(connectionID string) {
	identifiers, err := service.repository.idsForConnection(connectionID)
	if err != nil {
		return
	}
	for _, identifier := range identifiers {
		_ = service.Cancel(identifier)
	}
}

func (service *Service) publishTransfer(identifier string) {
	value, err := service.repository.get(identifier)
	if err != nil {
		return
	}
	service.mutex.Lock()
	if active, found := service.running[identifier]; found {
		value.TransferredBytes = active.transferred.Load()
	}
	service.mutex.Unlock()
	service.publish(domain.EventTransferChanged, value.Transfer)
}

func (service *Service) publishSummary() {
	if summary, err := service.Summary(); err == nil {
		service.publish(domain.EventTransfersSummary, summary)
	}
}

func (service *Service) publish(name string, payload any) {
	if service.dependencies.Publisher != nil {
		service.dependencies.Publisher.Publish(name, payload)
	}
}

// signal wakes the scheduler.
func (service *Service) signal() {
	select {
	case service.wake <- struct{}{}:
	default:
	}
}

// folderChanged tells the panes a folder changed, at most once a second per
// folder.
func (service *Service) folderChanged(sessionID string, folder string) {
	const debounce = time.Second
	key := sessionID + "|" + folder
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if _, pending := service.changedTimer[key]; pending {
		return
	}
	service.changedTimer[key] = time.AfterFunc(debounce, func() {
		service.mutex.Lock()
		delete(service.changedTimer, key)
		service.mutex.Unlock()
		if service.dependencies.Sessions != nil {
			service.dependencies.Sessions.FolderChanged(sessionID, folder)
		}
	})
}

func (service *Service) setAwake(awake bool) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if awake && service.releaseAwake == nil && service.dependencies.KeepAwake != nil && service.preferences().KeepAwake {
		if release, err := service.dependencies.KeepAwake(); err == nil {
			service.releaseAwake = release
		}
	}
	if !awake && service.releaseAwake != nil {
		service.releaseAwake()
		service.releaseAwake = nil
	}
}
