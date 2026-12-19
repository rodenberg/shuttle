package transfers

import (
	"context"
	"fmt"
	"time"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// waitInterval is how often Wait reads the transfer.
const waitInterval = 200 * time.Millisecond

// WaitBatch blocks until every transfer of a batch has ended, including the
// ones a folder adds while it is walked. It returns an error when any failed
// or was canceled.
//
//wails:ignore
func (service *Service) WaitBatch(ctx context.Context, batchID string) error {
	ticker := time.NewTicker(waitInterval)
	defer ticker.Stop()
	for {
		service.mutex.Lock()
		planning := service.planning[batchID] > 0
		service.mutex.Unlock()
		if !planning {
			counts, err := service.repository.batchCounts(batchID)
			if err != nil {
				return err
			}
			if counts[domain.TransferQueued]+counts[domain.TransferActive]+counts[domain.TransferPaused] == 0 {
				switch {
				case counts[domain.TransferFailed] > 0:
					return failures.New(failures.KindConnectionLost, fmt.Sprintf("%d of the transfers failed", counts[domain.TransferFailed]))
				case counts[domain.TransferCanceled] > 0:
					return failures.New(failures.KindCanceled, "The transfer was canceled")
				}
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// Wait blocks until a transfer ends and returns it. A failed or canceled
// transfer returns an error with its reason.
//
//wails:ignore
func (service *Service) Wait(ctx context.Context, identifier string) (domain.Transfer, error) {
	ticker := time.NewTicker(waitInterval)
	defer ticker.Stop()
	for {
		value, err := service.repository.get(identifier)
		if err != nil {
			return domain.Transfer{}, err
		}
		switch value.Status {
		case domain.TransferFinished, domain.TransferSkipped:
			return value.Transfer, nil
		case domain.TransferFailed:
			return value.Transfer, failures.New(failures.Kind(value.FailureKind), value.FailureMessage)
		case domain.TransferCanceled:
			return value.Transfer, failures.New(failures.KindCanceled, "The transfer was canceled")
		}
		select {
		case <-ctx.Done():
			return value.Transfer, ctx.Err()
		case <-ticker.C:
		}
	}
}
