package transfers

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"shuttle/src/domain"
)

const (
	progressInterval       = 100 * time.Millisecond
	summaryInterval        = time.Second
	persistInterval        = 2 * time.Second
	speedWindow            = 5 * time.Second
	scheduleInterval       = time.Second
	poolJanitorInterval    = 15 * time.Second
	queuedCandidatesToRead = 500
)

// Why a running transfer was stopped.
const (
	reasonPause  = "pause"
	reasonCancel = "cancel"
)

type speedSample struct {
	at    time.Time
	bytes int64
}

// activeTransfer is a transfer a worker runs.
type activeTransfer struct {
	identifier   string
	batchID      string
	sessionKey   string
	direction    string
	cancel       context.CancelFunc
	transferred  atomic.Int64
	reason       atomic.Value
	samplesMutex sync.Mutex
	samples      []speedSample
}

func (active *activeTransfer) interrupt(reason string) {
	active.reason.Store(reason)
	active.cancel()
}

func (active *activeTransfer) stopReason() string {
	reason, _ := active.reason.Load().(string)
	return reason
}

// sample records the bytes now and drops samples older than the window.
func (active *activeTransfer) sample(now time.Time) {
	active.samplesMutex.Lock()
	defer active.samplesMutex.Unlock()
	active.samples = append(active.samples, speedSample{at: now, bytes: active.transferred.Load()})
	cutoff := now.Add(-speedWindow)
	for len(active.samples) > 2 && active.samples[1].at.Before(cutoff) {
		active.samples = active.samples[1:]
	}
}

// speed is the average over the last five seconds, in bytes per second.
func (active *activeTransfer) speed() float64 {
	active.samplesMutex.Lock()
	defer active.samplesMutex.Unlock()
	if len(active.samples) < 2 {
		return 0
	}
	first, last := active.samples[0], active.samples[len(active.samples)-1]
	elapsed := last.at.Sub(first.at).Seconds()
	if elapsed <= 0 {
		return 0
	}
	return float64(last.bytes-first.bytes) / elapsed
}

// loop schedules transfers and publishes their progress.
func (service *Service) loop(ctx context.Context) {
	defer close(service.stopped)
	progressTicker := time.NewTicker(progressInterval)
	defer progressTicker.Stop()
	scheduleTicker := time.NewTicker(scheduleInterval)
	defer scheduleTicker.Stop()
	janitor := time.NewTicker(poolJanitorInterval)
	defer janitor.Stop()
	lastSummary, lastPersist := time.Time{}, time.Time{}
	service.schedule()
	for {
		select {
		case <-ctx.Done():
			return
		case <-service.wake:
			service.schedule()
		case <-scheduleTicker.C:
			service.schedule()
		case <-janitor.C:
			service.pool.closeIdle()
		case now := <-progressTicker.C:
			running := service.snapshotRunning()
			if len(running) == 0 {
				continue
			}
			progress := make([]domain.TransferProgress, 0, len(running))
			for _, active := range running {
				active.sample(now)
				progress = append(progress, domain.TransferProgress{ID: active.identifier, TransferredBytes: active.transferred.Load(), BytesPerSecond: active.speed()})
			}
			service.publish(domain.EventTransfersProgress, domain.TransfersProgressEvent{Transfers: progress})
			if now.Sub(lastSummary) >= summaryInterval {
				lastSummary = now
				service.publishSummary()
			}
			if now.Sub(lastPersist) >= persistInterval {
				lastPersist = now
				for _, active := range running {
					_ = service.repository.setProgress(active.identifier, active.transferred.Load())
				}
			}
		}
	}
}

func (service *Service) snapshotRunning() []*activeTransfer {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	running := make([]*activeTransfer, 0, len(service.running))
	for _, active := range service.running {
		running = append(running, active)
	}
	return running
}

// schedule starts queued transfers while there is room: the global limit,
// the limit of each connection, batches served in turn so a large batch
// does not block a small one.
func (service *Service) schedule() {
	values := service.preferences()
	service.mutex.Lock()
	room := values.MaximumConcurrent - len(service.running)
	service.mutex.Unlock()
	if room <= 0 {
		return
	}
	queued, err := service.repository.list([]string{domain.TransferQueued}, queuedCandidatesToRead, false)
	if err != nil || len(queued) == 0 {
		return
	}
	for _, picked := range service.pick(queued, room) {
		service.launch(picked)
	}
}

// pick chooses the transfers to start, round-robin over batches in queue
// order, first in first out within a batch.
func (service *Service) pick(queued []row, room int) []row {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	now := service.now()
	perSession := map[string]int{}
	for _, active := range service.running {
		perSession[active.sessionKey]++
	}
	batchOrder := []string{}
	byBatch := map[string][]row{}
	for _, candidate := range queued {
		if retry, waiting := service.retryAt[candidate.ID]; waiting && now.Before(retry) {
			continue
		}
		if _, running := service.running[candidate.ID]; running {
			continue
		}
		if _, seen := byBatch[candidate.BatchID]; !seen {
			batchOrder = append(batchOrder, candidate.BatchID)
		}
		byBatch[candidate.BatchID] = append(byBatch[candidate.BatchID], candidate)
	}
	picked := []row{}
	for room > 0 {
		progressed := false
		for _, batchID := range batchOrder {
			if room == 0 {
				break
			}
			candidates := byBatch[batchID]
			for len(candidates) > 0 {
				candidate := candidates[0]
				candidates = candidates[1:]
				key := sessionKeyOf(candidate)
				if perSession[key] >= service.limitFor(candidate) {
					candidates = nil
					break
				}
				perSession[key]++
				picked = append(picked, candidate)
				room--
				progressed = true
				break
			}
			byBatch[batchID] = candidates
		}
		if !progressed {
			break
		}
	}
	return picked
}

// limitFor returns how many transfers of the candidate's connection may run.
func (service *Service) limitFor(candidate row) int {
	global := service.preferences().MaximumConcurrent
	limit := global
	if target, err := service.dependencies.Sessions.TargetOf(candidate.SessionID); err == nil && target.MaximumTransfers > 0 {
		limit = min(limit, target.MaximumTransfers)
	}
	if lowered, found := service.pool.limit(candidate.SessionID, candidate.ConnectionID); found {
		limit = min(limit, lowered)
	}
	return max(1, limit)
}

func sessionKeyOf(candidate row) string {
	return poolKey(candidate.SessionID, candidate.ConnectionID)
}

func (service *Service) launch(candidate row) {
	ctx, cancel := context.WithCancel(context.Background())
	active := &activeTransfer{identifier: candidate.ID, batchID: candidate.BatchID, sessionKey: sessionKeyOf(candidate), direction: candidate.Direction, cancel: cancel}
	active.transferred.Store(candidate.TransferredBytes)
	service.mutex.Lock()
	service.running[candidate.ID] = active
	delete(service.retryAt, candidate.ID)
	first := len(service.running) == 1
	service.mutex.Unlock()
	if first {
		service.setAwake(true)
	}
	if err := service.repository.setStatus(candidate.ID, domain.TransferActive, service.now()); err != nil {
		service.finishRunning(candidate.ID)
		return
	}
	_ = service.repository.incrementAttempts(candidate.ID)
	service.publishTransfer(candidate.ID)
	go func() {
		defer cancel()
		service.work(ctx, active)
	}()
}

func (service *Service) finishRunning(identifier string) {
	service.mutex.Lock()
	delete(service.running, identifier)
	empty := len(service.running) == 0
	service.mutex.Unlock()
	if empty {
		service.setAwake(false)
	}
	service.signal()
}

// checkBatch publishes batch:finished and notifies once nothing of the
// batch remains to do.
func (service *Service) checkBatch(batchID string) {
	service.mutex.Lock()
	planning := service.planning[batchID] > 0
	alreadyNotified := service.notified[batchID]
	service.mutex.Unlock()
	if planning || alreadyNotified {
		return
	}
	counts, err := service.repository.batchCounts(batchID)
	if err != nil || counts[domain.TransferQueued]+counts[domain.TransferActive]+counts[domain.TransferPaused] > 0 {
		return
	}
	owner, err := service.repository.batch(batchID)
	if err != nil {
		return
	}
	service.mutex.Lock()
	if service.notified[batchID] {
		// Two transfers of the batch ended at once: one announces it.
		service.mutex.Unlock()
		return
	}
	service.notified[batchID] = true
	delete(service.listings, batchID)
	delete(service.askMutexes, batchID)
	service.mutex.Unlock()
	event := domain.BatchFinishedEvent{
		BatchID: batchID, ConnectionName: owner.ConnectionName, Direction: owner.Direction,
		Finished: counts[domain.TransferFinished], Failed: counts[domain.TransferFailed], Skipped: counts[domain.TransferSkipped],
	}
	service.publish(domain.EventBatchFinished, event)
	service.notifyBatch(owner, event)
}

func (service *Service) notifyBatch(owner batch, event domain.BatchFinishedEvent) {
	if service.dependencies.Notifier == nil || owner.Origin == domain.OriginEdit || event.Finished+event.Failed == 0 {
		return
	}
	verb := map[string]string{domain.DirectionUpload: "uploaded to", domain.DirectionDownload: "downloaded from", domain.DirectionCopy: "copied to"}[owner.Direction]
	total := event.Finished + event.Failed
	if event.Failed == 0 {
		service.dependencies.Notifier.Notify(domain.NotificationBatchFinished,
			fmt.Sprintf("%s %s %s", countFiles(event.Finished), verb, owner.ConnectionName), "", owner.SessionID)
		return
	}
	service.dependencies.Notifier.Notify(domain.NotificationBatchFailed,
		fmt.Sprintf("%d of %s %s %s, %d failed", event.Finished, countFiles(total), verb, owner.ConnectionName, event.Failed), "", owner.SessionID)
}

func countFiles(count int) string {
	if count == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", count)
}
