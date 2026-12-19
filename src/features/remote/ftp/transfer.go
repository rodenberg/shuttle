package ftp

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	ftplibrary "github.com/jlaffaye/ftp"

	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// errWriteAborted ends an upload the engine aborted.
var errWriteAborted = errors.New("the upload was aborted")

// OpenRead starts a download at an offset. The reader holds the connection
// until it is closed.
func (fileSystem *FileSystem) OpenRead(ctx context.Context, path string, offset int64) (io.ReadCloser, error) {
	if err := fileSystem.acquire(ctx); err != nil {
		return nil, err
	}
	if offset < 0 {
		offset = 0
	}
	response, err := fileSystem.connection.RetrFrom(fileSystem.serverPath(path), uint64(offset))
	if err != nil {
		fileSystem.release()
		return nil, mapError(err, path, operationRead)
	}
	reader := &downloadReader{fileSystem: fileSystem, response: response, path: path}
	reader.stopWatching = context.AfterFunc(ctx, func() {
		// Unblocks a Read waiting on the network.
		_ = response.SetDeadline(time.Now())
	})
	return reader, nil
}

type downloadReader struct {
	fileSystem   *FileSystem
	response     *ftplibrary.Response
	path         string
	stopWatching func() bool
	once         sync.Once
	closeErr     error
}

func (reader *downloadReader) Read(buffer []byte) (int, error) {
	count, err := reader.response.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		return count, mapError(err, reader.path, operationRead)
	}
	return count, err
}

func (reader *downloadReader) Close() error {
	reader.once.Do(func() {
		reader.stopWatching()
		if err := reader.response.Close(); err != nil {
			reader.closeErr = mapError(err, reader.path, operationRead)
		}
		reader.fileSystem.release()
	})
	return reader.closeErr
}

// OpenWrite starts an upload at an offset (REST then STOR). The data goes
// through a pipe to the STOR command running in the background, and the
// writer holds the connection until it is committed or aborted.
func (fileSystem *FileSystem) OpenWrite(ctx context.Context, path string, offset int64, _ remote.WriteOptions) (remote.Writer, error) {
	if err := fileSystem.acquire(ctx); err != nil {
		return nil, err
	}
	if offset < 0 {
		offset = 0
	}
	pipeReader, pipeWriter := io.Pipe()
	writer := &uploadWriter{ctx: ctx, fileSystem: fileSystem, path: remote.Clean(path), pipe: pipeWriter, done: make(chan error, 1)}
	serverPath := fileSystem.serverPath(path)
	go func() {
		err := fileSystem.connection.StorFrom(serverPath, pipeReader, uint64(offset))
		// A Write still waiting learns the upload ended.
		if err != nil {
			pipeReader.CloseWithError(err)
		} else {
			pipeReader.Close()
		}
		writer.done <- err
	}()
	writer.stopWatching = context.AfterFunc(ctx, func() {
		pipeWriter.CloseWithError(failures.Wrap(failures.KindCanceled, "The upload was canceled", ctx.Err()))
	})
	return writer, nil
}

type uploadWriter struct {
	// ctx is checked before each write: the watcher closing the pipe on
	// cancel runs in the background and may come late.
	ctx          context.Context
	fileSystem   *FileSystem
	path         string
	pipe         *io.PipeWriter
	done         chan error
	stopWatching func() bool
	once         sync.Once
	finished     bool
}

func (writer *uploadWriter) Write(data []byte) (int, error) {
	if err := writer.ctx.Err(); err != nil {
		return 0, failures.Wrap(failures.KindCanceled, "The upload was canceled", err)
	}
	count, err := writer.pipe.Write(data)
	if err != nil {
		return count, mapError(err, writer.path, operationWrite)
	}
	return count, nil
}

// Commit ends the data connection, waits for the server and asks the size
// it stored.
func (writer *uploadWriter) Commit(context.Context) (remote.Stored, error) {
	if writer.finished {
		return remote.Stored{}, failures.New(failures.KindInvalidInput, "The upload is already finished")
	}
	writer.finished = true
	writer.pipe.Close()
	err := <-writer.done
	defer writer.finish()
	if err != nil {
		return remote.Stored{}, mapError(err, writer.path, operationWrite)
	}
	size, err := writer.fileSystem.connection.FileSize(writer.fileSystem.serverPath(writer.path))
	if err != nil {
		entry, statErr := writer.fileSystem.statLocked(writer.path)
		if statErr != nil {
			return remote.Stored{}, statErr
		}
		size = entry.Size
	}
	return remote.Stored{Size: size}, nil
}

// Abort ends the data connection and, unless keep, deletes the partial
// file.
func (writer *uploadWriter) Abort(_ context.Context, keep bool) error {
	if writer.finished {
		return nil
	}
	writer.finished = true
	writer.pipe.CloseWithError(errWriteAborted)
	<-writer.done
	defer writer.finish()
	if keep {
		return nil
	}
	if err := writer.fileSystem.connection.Delete(writer.fileSystem.serverPath(writer.path)); err != nil {
		mapped := mapError(err, writer.path, operationRead)
		if failures.Is(mapped, failures.KindNotFound) {
			return nil
		}
		return mapped
	}
	return nil
}

func (writer *uploadWriter) finish() {
	writer.once.Do(func() {
		writer.stopWatching()
		writer.fileSystem.release()
	})
}
