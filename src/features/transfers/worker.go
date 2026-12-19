package transfers

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"path/filepath"
	"strings"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

const (
	copyBufferSize          = 256 * 1024
	failureDetailLines      = 12
	maximumObjectSize       = 5 * 1024 * 1024 * 1024 * 1024
	uploadTemporarySuffix   = ".filepart"
	downloadTemporarySuffix = ".download"
)

// errSkipped ends a transfer whose file already exists and is kept.
var errSkipped = errors.New("skipped")

// ends of a transfer.
type side struct {
	sessionID    string
	connectionID string
	path         string
	fileSystem   remote.FileSystem
	local        bool
}

// work runs one transfer to its end: finished, skipped, paused, canceled,
// failed or queued again for a retry.
func (service *Service) work(ctx context.Context, active *activeTransfer) {
	defer service.finishRunning(active.identifier)
	value, err := service.repository.get(active.identifier)
	if err != nil {
		return
	}
	owner, err := service.repository.batch(value.BatchID)
	if err != nil {
		return
	}
	source, destination := endsOf(value, owner)
	healthy := map[*side]bool{&source: true, &destination: true}
	for _, end := range []*side{&source, &destination} {
		if end.local {
			end.fileSystem = service.local
			continue
		}
		fileSystem, dialErr := service.pool.acquire(ctx, end.sessionID, end.connectionID)
		if dialErr != nil {
			err = dialErr
			break
		}
		end.fileSystem = fileSystem
	}
	if err == nil {
		err = service.transfer(ctx, active, value, owner, &source, &destination)
	}
	for _, end := range []*side{&source, &destination} {
		if !end.local && end.fileSystem != nil {
			brokenConnection := err != nil && (failures.Is(err, failures.KindConnectionLost) || ctx.Err() != nil)
			service.pool.release(end.sessionID, end.connectionID, end.fileSystem, healthy[end] && !brokenConnection)
		}
	}
	service.conclude(active, value, owner, &destination, err)
}

// endsOf returns the source and destination of a transfer.
func endsOf(value row, owner batch) (side, side) {
	local := side{sessionID: LocalSessionID, local: true, path: value.LocalPath}
	remoteSide := side{sessionID: owner.SessionID, connectionID: owner.ConnectionID, path: value.RemotePath}
	switch owner.Direction {
	case domain.DirectionDownload:
		return remoteSide, local
	case domain.DirectionCopy:
		source := side{sessionID: owner.SourceSessionID, connectionID: owner.SourceConnectionID, path: value.LocalPath}
		return source, remoteSide
	}
	return local, remoteSide
}

func (service *Service) transfer(ctx context.Context, active *activeTransfer, value row, owner batch, source *side, destination *side) error {
	values := service.preferences()
	sourceEntry, err := source.fileSystem.Stat(ctx, source.path)
	if err != nil {
		return err
	}
	if sourceEntry.IsFolder() {
		return failures.New(failures.KindInvalidInput, source.path+" is a folder")
	}
	if !destination.local && destination.fileSystem.Capabilities().Buckets && sourceEntry.Size > maximumObjectSize {
		return failures.New(failures.KindInvalidInput, "S3 objects cannot be larger than 5 TB")
	}
	state := readResumeState(value.ResumeState)
	if state.SourceSize != 0 && (state.SourceSize != sourceEntry.Size || !state.SourceModified.Equal(sourceEntry.ModifiedAt)) {
		service.log(owner, "The source changed since the transfer stopped, starting over: "+source.path)
		state = resumeState{}
		active.transferred.Store(0)
	}
	_ = service.repository.setSource(value.ID, sourceEntry.Size, sourceEntry.ModifiedAt)

	resuming := state.TemporaryPath != "" || state.Upload != ""
	writePath := destination.path
	offset := int64(0)
	if !resuming {
		action, finalPath, err := service.resolveConflict(ctx, owner, value, sourceEntry, destination)
		if err != nil {
			return err
		}
		if action == actionSkip {
			return errSkipped
		}
		if finalPath != destination.path {
			destination.path = finalPath
			writePath = finalPath
			_ = service.repository.setDestination(value.ID, finalPath, destination.local)
		}
		if action == actionResume {
			if existing, statErr := destination.fileSystem.Stat(ctx, destination.path); statErr == nil && existing.Size < sourceEntry.Size {
				offset = existing.Size
			}
		}
	}
	if err := service.ensureFolder(ctx, owner, destination); err != nil {
		return err
	}
	_, atomic := destination.fileSystem.(remote.Atomic)
	atomic = atomic && destination.fileSystem.(remote.Atomic).AtomicWrites()
	temporary := !atomic && offset == 0 && service.useTemporaryName(owner, destination, values)
	if temporary {
		writePath = temporaryPathOf(destination, owner.Direction)
		if resuming && state.TemporaryPath == writePath {
			if partial, statErr := destination.fileSystem.Stat(ctx, writePath); statErr == nil && partial.Size <= sourceEntry.Size {
				offset = partial.Size
			}
		}
	}
	state = resumeState{TemporaryPath: pathIf(temporary, writePath), Destination: destination.path, SourceSize: sourceEntry.Size, SourceModified: sourceEntry.ModifiedAt, Upload: state.Upload}
	_ = service.repository.setResumeState(value.ID, state.encode())

	options := remote.WriteOptions{
		Size: sourceEntry.Size, ModifiedAt: sourceEntry.ModifiedAt, ResumeState: state.Upload,
		MultipartThreshold: values.MultipartThreshold, PartSize: values.PartSize, PartConcurrency: values.PartConcurrency,
		OnResumeState: func(upload string) {
			state.Upload = upload
			_ = service.repository.setResumeState(value.ID, state.encode())
		},
	}
	writer, err := destination.fileSystem.OpenWrite(ctx, writePath, offset, options)
	if err != nil {
		return err
	}
	if resumable, canResume := writer.(remote.Resumable); canResume {
		offset = resumable.ResumeOffset()
	}
	active.transferred.Store(offset)
	reader, err := source.fileSystem.OpenRead(ctx, source.path, offset)
	if err != nil {
		_ = writer.Abort(ctx, true)
		return err
	}
	checksum := md5.New()
	copyErr := service.copyData(ctx, active, owner.Direction, reader, writer, checksumIf(offset == 0, checksum))
	reader.Close()
	if copyErr != nil {
		keep := ctx.Err() != nil && active.stopReason() == reasonPause || !failures.Permanent(copyErr) && active.stopReason() != reasonCancel
		_ = writer.Abort(context.Background(), keep)
		if active.stopReason() == reasonCancel && temporary {
			_ = destination.fileSystem.Remove(context.Background(), writePath)
		}
		return copyErr
	}
	stored, err := writer.Commit(ctx)
	if err != nil {
		return err
	}
	verification := ""
	// A copy that fails its check is not kept under the temporary name.
	discard := func() {
		if temporary {
			_ = destination.fileSystem.Remove(context.Background(), writePath)
		}
		_ = service.repository.reset(value.ID)
	}
	if values.Verify {
		if stored.Size != sourceEntry.Size {
			discard()
			return failures.New(failures.KindVerificationFailed, fmt.Sprintf("The size does not match: %d bytes sent, %d stored. The file may have changed while it was being transferred.", sourceEntry.Size, stored.Size))
		}
		verification = domain.VerificationSize
		if stored.Verified == domain.VerificationChecksum {
			verification = domain.VerificationChecksum
		} else if offset == 0 && sourceEntry.ContentMD5 != "" {
			if !strings.EqualFold(hex.EncodeToString(checksum.Sum(nil)), sourceEntry.ContentMD5) {
				discard()
				return failures.New(failures.KindVerificationFailed, "The checksum does not match")
			}
			verification = domain.VerificationChecksum
		}
	}
	if temporary {
		if err := destination.fileSystem.Rename(ctx, writePath, destination.path); err != nil {
			return err
		}
	}
	if values.PreserveTimes && !atomic && destination.fileSystem.Capabilities().SetModifiedTime || destination.local && values.PreserveTimes {
		_ = destination.fileSystem.SetModifiedTime(ctx, destination.path, sourceEntry.ModifiedAt)
	}
	return service.repository.finish(value.ID, verification, sourceEntry.Size, service.now())
}

// copyData reads, waits for the speed limit, writes and counts.
func (service *Service) copyData(ctx context.Context, active *activeTransfer, direction string, reader io.Reader, writer io.Writer, checksum hash.Hash) error {
	limiter := service.upload
	if direction == domain.DirectionDownload {
		limiter = service.download
	}
	buffer := make([]byte, copyBufferSize)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		count, readErr := reader.Read(buffer)
		if count > 0 {
			if err := limiter.Wait(ctx, count); err != nil {
				return err
			}
			if _, err := writer.Write(buffer[:count]); err != nil {
				return connectionError(ctx, err)
			}
			if checksum != nil {
				checksum.Write(buffer[:count])
			}
			active.transferred.Add(int64(count))
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return connectionError(ctx, readErr)
		}
	}
}

// connectionError makes an untyped error in the middle of a copy a
// connection loss, which is retried with resume.
func connectionError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if failures.KindOf(err) != "" {
		return err
	}
	return failures.Wrap(failures.KindConnectionLost, "The connection dropped during the transfer", err)
}

// conclude records how a transfer ended.
func (service *Service) conclude(active *activeTransfer, value row, owner batch, destination *side, err error) {
	now := service.now()
	switch {
	case err == nil:
		service.mutex.Lock()
		delete(service.retryAt, value.ID)
		service.mutex.Unlock()
		service.countBytes(owner, active.transferred.Load())
		service.rememberDestination(owner, destination)
		service.folderChanged(destinationSessionOf(owner), parentOf(destination))
	case errors.Is(err, errSkipped):
		_ = service.repository.setStatus(value.ID, domain.TransferSkipped, now)
	case active.stopReason() == reasonPause:
		_ = service.repository.setProgress(value.ID, active.transferred.Load())
		_ = service.repository.setStatus(value.ID, domain.TransferPaused, now)
	case active.stopReason() == reasonCancel || failures.Is(err, failures.KindCanceled):
		_ = service.repository.setStatus(value.ID, domain.TransferCanceled, now)
		_ = service.repository.setResumeState(value.ID, "{}")
	default:
		_ = service.repository.setProgress(value.ID, active.transferred.Load())
		service.retryOrFail(value, owner, err)
	}
	service.publishTransfer(value.ID)
	service.publishSummary()
	service.checkBatch(value.BatchID)
}

func (service *Service) retryOrFail(value row, owner batch, err error) {
	values := service.preferences()
	current, readErr := service.repository.get(value.ID)
	attempts := value.Attempts + 1
	if readErr == nil {
		attempts = current.Attempts
	}
	retries := values.RetryCount
	if failures.Is(err, failures.KindVerificationFailed) {
		retries = min(retries, 1)
	}
	if !failures.Permanent(err) && attempts <= retries {
		service.mutex.Lock()
		service.retryAt[value.ID] = service.now().Add(values.retryDelay())
		service.mutex.Unlock()
		_ = service.repository.setStatus(value.ID, domain.TransferQueued, service.now())
		service.log(owner, fmt.Sprintf("Retrying %s in %s: %s", filepath.Base(value.RemotePath), values.retryDelay(), failures.MessageOf(err)))
		return
	}
	kind := string(failures.KindOf(err))
	if failures.Is(err, failures.KindTooManyConnections) {
		if service.pool.lower(owner.SessionID, owner.ConnectionID, 1) {
			service.log(owner, "The server refused more connections; transfers to it now run one at a time")
		}
	}
	if kind == "" {
		kind = "unknown"
	}
	_ = service.repository.fail(value.ID, kind, failures.MessageOf(err), service.failureDetail(owner), service.now())
	if failures.Permanent(err) || service.preferences().AbortFailedUploads {
		state := readResumeState(current.ResumeState)
		if state.Upload != "" && service.preferences().AbortFailedUploads {
			go service.removePartial(current)
		}
	}
}

func (service *Service) failureDetail(owner batch) string {
	if service.dependencies.Sessions == nil {
		return ""
	}
	lines := service.dependencies.Sessions.RecentLog(owner.SessionID, failureDetailLines)
	texts := make([]string, 0, len(lines))
	for _, line := range lines {
		texts = append(texts, line.Time.Format("15:04:05")+" "+line.Text)
	}
	return strings.Join(texts, "\n")
}

func (service *Service) log(owner batch, text string) {
	_ = owner
	_ = text
}

func (service *Service) countBytes(owner batch, bytes int64) {
	if service.dependencies.Sessions == nil {
		return
	}
	switch owner.Direction {
	case domain.DirectionUpload, domain.DirectionCopy:
		service.dependencies.Sessions.AddTransferredBytes(owner.SessionID, bytes, 0)
	case domain.DirectionDownload:
		service.dependencies.Sessions.AddTransferredBytes(owner.SessionID, 0, bytes)
	}
}

func (service *Service) useTemporaryName(owner batch, destination *side, values Preferences) bool {
	if destination.local {
		return values.TemporaryName
	}
	if target, err := service.dependencies.Sessions.TargetOf(owner.SessionID); err == nil && target.TemporaryName != nil {
		return *target.TemporaryName
	}
	return values.TemporaryName
}

func temporaryPathOf(destination *side, direction string) string {
	if destination.local {
		return destination.path + downloadTemporarySuffix
	}
	_ = direction
	return destination.path + uploadTemporarySuffix
}

func destinationSessionOf(owner batch) string {
	if owner.Direction == domain.DirectionDownload {
		return LocalSessionID
	}
	return owner.SessionID
}

func parentOf(end *side) string {
	if end.local {
		return filepath.Dir(end.path)
	}
	return remote.Parent(end.path)
}

func pathIf(condition bool, path string) string {
	if condition {
		return path
	}
	return ""
}

func checksumIf(condition bool, checksum hash.Hash) hash.Hash {
	if condition {
		return checksum
	}
	return nil
}

func writeOptionsForAbort(state resumeState) remote.WriteOptions {
	return remote.WriteOptions{Size: state.SourceSize, ResumeState: state.Upload, MultipartThreshold: 1, PartSize: minimumPartSize}
}

var _ = time.Second
