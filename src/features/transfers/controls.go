package transfers

import (
	"context"
	"encoding/json"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// Pause stops a transfer, keeping what it can resume from.
func (service *Service) Pause(identifier string) error {
	service.mutex.Lock()
	active, running := service.running[identifier]
	service.mutex.Unlock()
	if running {
		active.interrupt(reasonPause)
		return nil
	}
	value, err := service.repository.get(identifier)
	if err != nil {
		return err
	}
	if value.Status != domain.TransferQueued {
		return nil
	}
	return service.changeStatus(identifier, domain.TransferPaused)
}

// Resume puts a paused or failed transfer back in the queue, resuming
// where it can.
func (service *Service) Resume(identifier string) error {
	value, err := service.repository.get(identifier)
	if err != nil {
		return err
	}
	switch value.Status {
	case domain.TransferPaused, domain.TransferFailed, domain.TransferCanceled:
	default:
		return nil
	}
	if err := service.repository.setStatus(identifier, domain.TransferQueued, service.now()); err != nil {
		return err
	}
	service.forgetRestored()
	service.afterChange(identifier)
	return nil
}

// Retry starts a transfer again from the beginning.
func (service *Service) Retry(identifier string) error {
	if err := service.repository.reset(identifier); err != nil {
		return err
	}
	return service.Resume(identifier)
}

// Cancel stops a transfer for good and removes its partial file.
func (service *Service) Cancel(identifier string) error {
	service.mutex.Lock()
	active, running := service.running[identifier]
	service.mutex.Unlock()
	if running {
		active.interrupt(reasonCancel)
		return nil
	}
	value, err := service.repository.get(identifier)
	if err != nil {
		return err
	}
	if value.Status == domain.TransferFinished || value.Status == domain.TransferCanceled {
		return nil
	}
	if err := service.changeStatus(identifier, domain.TransferCanceled); err != nil {
		return err
	}
	go service.removePartial(value)
	service.checkBatch(value.BatchID)
	return nil
}

// Dismiss removes a finished, failed or canceled transfer from the lists.
func (service *Service) Dismiss(identifier string) error {
	value, err := service.repository.get(identifier)
	if err != nil {
		return err
	}
	if value.Status == domain.TransferActive || value.Status == domain.TransferQueued {
		return failures.New(failures.KindConflict, "Cancel the transfer before removing it")
	}
	if err := service.repository.delete(identifier); err != nil {
		return err
	}
	service.publishSummary()
	return nil
}

// MoveToTop puts a queued transfer first.
func (service *Service) MoveToTop(identifier string) error {
	if err := service.repository.moveToTop(identifier); err != nil {
		return err
	}
	service.afterChange(identifier)
	return nil
}

// PauseAll pauses every queued and running transfer.
func (service *Service) PauseAll() error {
	service.mutex.Lock()
	running := make([]*activeTransfer, 0, len(service.running))
	for _, active := range service.running {
		running = append(running, active)
	}
	service.mutex.Unlock()
	for _, active := range running {
		active.interrupt(reasonPause)
	}
	if _, err := service.repository.updateStatuses([]string{domain.TransferQueued}, domain.TransferPaused); err != nil {
		return err
	}
	service.publishSummary()
	return nil
}

// ResumeAll queues every paused transfer again.
func (service *Service) ResumeAll() error {
	if _, err := service.repository.updateStatuses([]string{domain.TransferPaused}, domain.TransferQueued); err != nil {
		return err
	}
	service.forgetRestored()
	service.publishSummary()
	service.signal()
	return nil
}

// ClearFinished removes the finished, skipped and canceled transfers.
func (service *Service) ClearFinished() error {
	if err := service.repository.deleteStatuses([]string{domain.TransferFinished, domain.TransferSkipped, domain.TransferCanceled}); err != nil {
		return err
	}
	service.publishSummary()
	return nil
}

// ClearFailed removes the failed transfers.
func (service *Service) ClearFailed() error {
	failed, err := service.repository.list([]string{domain.TransferFailed}, 0, false)
	if err != nil {
		return err
	}
	for _, value := range failed {
		go service.removePartial(value)
	}
	if err := service.repository.deleteStatuses([]string{domain.TransferFailed}); err != nil {
		return err
	}
	service.publishSummary()
	return nil
}

// RetryAllFailed queues every failed transfer again.
func (service *Service) RetryAllFailed() error {
	if _, err := service.repository.updateStatuses([]string{domain.TransferFailed}, domain.TransferQueued); err != nil {
		return err
	}
	service.publishSummary()
	service.signal()
	return nil
}

// ClearRestored drops the transfers brought back from last time.
func (service *Service) ClearRestored() error {
	paused, err := service.repository.list([]string{domain.TransferPaused}, 0, false)
	if err != nil {
		return err
	}
	for _, value := range paused {
		go service.removePartial(value)
	}
	if err := service.repository.deleteStatuses([]string{domain.TransferPaused}); err != nil {
		return err
	}
	service.forgetRestored()
	service.publishSummary()
	return nil
}

func (service *Service) forgetRestored() {
	service.mutex.Lock()
	service.restored = 0
	service.mutex.Unlock()
}

func (service *Service) changeStatus(identifier string, status string) error {
	if err := service.repository.setStatus(identifier, status, service.now()); err != nil {
		return err
	}
	service.afterChange(identifier)
	return nil
}

func (service *Service) afterChange(identifier string) {
	service.publishTransfer(identifier)
	service.publishSummary()
	service.signal()
}

// removePartial deletes the temporary file a stopped transfer left, and
// aborts an unfinished S3 upload.
func (service *Service) removePartial(value row) {
	state := readResumeState(value.ResumeState)
	if state.TemporaryPath == "" && state.Upload == "" {
		return
	}
	const cleanupTimeout = 30 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	sessionID, connectionID := value.SessionID, value.ConnectionID
	if value.Direction == domain.DirectionDownload {
		sessionID, connectionID = LocalSessionID, ""
	}
	fileSystem, err := service.pool.acquire(ctx, sessionID, connectionID)
	if err != nil {
		return
	}
	healthy := true
	if state.TemporaryPath != "" {
		if err := fileSystem.Remove(ctx, state.TemporaryPath); err != nil && failures.Is(err, failures.KindConnectionLost) {
			healthy = false
		}
	}
	if state.Upload != "" {
		if writer, err := fileSystem.OpenWrite(ctx, state.Destination, 0, writeOptionsForAbort(state)); err == nil {
			_ = writer.Abort(ctx, false)
		}
	}
	service.pool.release(sessionID, connectionID, fileSystem, healthy)
	_ = service.repository.setResumeState(value.ID, "{}")
}

// resumeState is what a stopped transfer keeps to continue.
type resumeState struct {
	TemporaryPath  string    `json:"temporaryPath,omitempty"`
	Destination    string    `json:"destination,omitempty"`
	SourceSize     int64     `json:"sourceSize,omitempty"`
	SourceModified time.Time `json:"sourceModified,omitempty"`
	// Upload is the adapter's own state, such as an S3 multipart upload.
	Upload string `json:"upload,omitempty"`
}

func readResumeState(text string) resumeState {
	var state resumeState
	_ = json.Unmarshal([]byte(text), &state)
	return state
}

func (state resumeState) encode() string {
	encoded, err := json.Marshal(state)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}
