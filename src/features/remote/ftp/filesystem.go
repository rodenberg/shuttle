package ftp

import (
	"context"
	"crypto/tls"
	"fmt"
	"strings"
	"time"

	ftplibrary "github.com/jlaffaye/ftp"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// FileSystem is one FTP control connection. FTP runs one data transfer at
// a time per control connection, so every operation takes the operation
// lock, and a reader or writer keeps it until it is closed, committed or
// aborted. Another call on the same FileSystem meanwhile waits for it, or
// for its own context. The transfer pool opens one FileSystem per worker.
type FileSystem struct {
	connection   *ftplibrary.ServerConn
	lock         chan struct{}
	logger       *protocolLogger
	encoding     *nameEncoding
	features     features
	capabilities domain.Capabilities
	info         remote.Info
	preciseTimes bool
}

func newFileSystem(connection *ftplibrary.ServerConn, user string, encryption string, attempt dialAttempt) *FileSystem {
	fileSystem := &FileSystem{
		connection:   connection,
		lock:         make(chan struct{}, 1),
		logger:       attempt.logger,
		encoding:     attempt.encoding,
		preciseTimes: connection.IsTimePreciseInList(),
	}
	fileSystem.features = readFeatures(connection)
	fileSystem.capabilities = domain.Capabilities{
		Permissions:     true,
		Rename:          true,
		Checksums:       fileSystem.hashCommand("sha256") != "" || fileSystem.hashCommand("md5") != "",
		ResumeUploads:   true,
		SetModifiedTime: connection.IsSetTimeSupported(),
		MinutePrecision: !fileSystem.preciseTimes,
	}
	home, err := connection.CurrentDir()
	if err != nil || home == "" {
		home = "/"
	}
	fileSystem.info = remote.Info{
		HomePath: remote.Clean(attempt.encoding.fromServer(home)),
		Banner:   attempt.logger.bannerText(),
		User:     user,
	}
	fileSystem.describeSecurity(encryption, attempt.verifier.connectionState())
	attempt.logger.info("Connected: " + fileSystem.info.Security)
	return fileSystem
}

func (fileSystem *FileSystem) describeSecurity(encryption string, state *tls.ConnectionState) {
	if encryption == domain.FTPEncryptionNone {
		fileSystem.info.Security = "Not encrypted"
		fileSystem.info.SecurityDetail = "Plain FTP: the password and the files travel unprotected."
		fileSystem.info.Insecure = true
		return
	}
	if state == nil {
		fileSystem.info.Security = "TLS"
		return
	}
	fileSystem.info.Security = tlsVersionName(state.Version)
	detail := fmt.Sprintf("%s, %s", tlsVersionName(state.Version), tls.CipherSuiteName(state.CipherSuite))
	if len(state.PeerCertificates) > 0 {
		leaf := state.PeerCertificates[0]
		detail += fmt.Sprintf("\nCertificate: %s\nIssuer: %s\nValid until: %s\nSHA-256: %s",
			leaf.Subject.String(), leaf.Issuer.String(), leaf.NotAfter.UTC().Format(time.RFC3339), Fingerprint(leaf))
	}
	if encryption == domain.FTPEncryptionImplicit {
		detail += "\nImplicit TLS"
	}
	fileSystem.info.SecurityDetail = detail
}

// acquire takes the operation lock, or gives up when the context ends.
func (fileSystem *FileSystem) acquire(ctx context.Context) error {
	select {
	case fileSystem.lock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return failures.Wrap(failures.KindCanceled, "The operation was canceled", ctx.Err())
	}
}

func (fileSystem *FileSystem) release() {
	<-fileSystem.lock
}

// Capabilities tells what the server supports.
func (fileSystem *FileSystem) Capabilities() domain.Capabilities { return fileSystem.capabilities }

// Info describes the connection.
func (fileSystem *FileSystem) Info() remote.Info { return fileSystem.info }

// AtomicWrites is false: the engine uploads under a temporary name.
func (*FileSystem) AtomicWrites() bool { return false }

// serverPath converts a path to what the server expects.
func (fileSystem *FileSystem) serverPath(path string) string {
	return fileSystem.encoding.toServer(remote.Clean(path))
}

// MakeFolder creates a folder and its missing parents.
func (fileSystem *FileSystem) MakeFolder(ctx context.Context, path string) error {
	if err := fileSystem.acquire(ctx); err != nil {
		return err
	}
	defer fileSystem.release()
	cleaned := remote.Clean(path)
	if cleaned == "/" {
		return nil
	}
	if err := fileSystem.connection.MakeDir(fileSystem.serverPath(cleaned)); err == nil {
		return nil
	}
	current := "/"
	for _, part := range strings.Split(strings.TrimPrefix(cleaned, "/"), "/") {
		current = remote.Join(current, part)
		entry, err := fileSystem.statLocked(current)
		if err == nil {
			if !entry.IsFolder() {
				return failures.New(failures.KindConflict, current+" exists and is not a folder")
			}
			continue
		}
		if !failures.Is(err, failures.KindNotFound) {
			return err
		}
		if err := fileSystem.connection.MakeDir(fileSystem.serverPath(current)); err != nil {
			return mapError(err, current, operationWrite)
		}
	}
	return nil
}

// Rename moves an entry, replacing a file at the destination.
func (fileSystem *FileSystem) Rename(ctx context.Context, from string, to string) error {
	if err := fileSystem.acquire(ctx); err != nil {
		return err
	}
	defer fileSystem.release()
	if existing, err := fileSystem.statLocked(to); err == nil && !existing.IsFolder() && remote.Clean(from) != remote.Clean(to) {
		if err := fileSystem.connection.Delete(fileSystem.serverPath(to)); err != nil {
			return mapError(err, to, operationWrite)
		}
	}
	if err := fileSystem.connection.Rename(fileSystem.serverPath(from), fileSystem.serverPath(to)); err != nil {
		return mapError(err, from, operationRead)
	}
	return nil
}

// Remove deletes a file or an empty folder.
func (fileSystem *FileSystem) Remove(ctx context.Context, path string) error {
	if err := fileSystem.acquire(ctx); err != nil {
		return err
	}
	defer fileSystem.release()
	entry, statErr := fileSystem.statLocked(path)
	if statErr == nil && entry.Kind == domain.EntryFolder {
		if err := fileSystem.connection.RemoveDir(fileSystem.serverPath(path)); err != nil {
			return mapError(err, path, operationWrite)
		}
		return nil
	}
	err := fileSystem.connection.Delete(fileSystem.serverPath(path))
	if err == nil {
		return nil
	}
	if statErr != nil {
		// The kind is unknown: the entry may be a folder MLST could not see.
		if folderErr := fileSystem.connection.RemoveDir(fileSystem.serverPath(path)); folderErr == nil {
			return nil
		}
	}
	return mapError(err, path, operationRead)
}

// SetModifiedTime sets the date with MFMT, where the server has it.
func (fileSystem *FileSystem) SetModifiedTime(ctx context.Context, path string, modified time.Time) error {
	if !fileSystem.capabilities.SetModifiedTime {
		return failures.New(failures.KindNotSupported, "This server cannot set modification times")
	}
	if err := fileSystem.acquire(ctx); err != nil {
		return err
	}
	defer fileSystem.release()
	if err := fileSystem.connection.SetTime(fileSystem.serverPath(path), modified); err != nil {
		return mapError(err, path, operationWrite)
	}
	return nil
}

// SetPermissions sends SITE CHMOD, to the content of a folder too when
// recursive.
func (fileSystem *FileSystem) SetPermissions(ctx context.Context, path string, mode uint32, recursive bool) error {
	if err := fileSystem.acquire(ctx); err != nil {
		return err
	}
	targets := []string{remote.Clean(path)}
	if recursive {
		found, err := fileSystem.collectLocked(ctx, path)
		if err != nil {
			fileSystem.release()
			return err
		}
		targets = append(targets, found...)
	}
	defer fileSystem.release()
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return failures.Wrap(failures.KindCanceled, "The operation was canceled", err)
		}
		if _, _, err := rawCommand(fileSystem.connection, ftplibrary.StatusCommandOK, "SITE CHMOD %o %s", mode&0o7777, fileSystem.serverPath(target)); err != nil {
			return mapError(err, target, operationWrite)
		}
	}
	return nil
}

// collectLocked lists every entry under a folder, links excluded.
func (fileSystem *FileSystem) collectLocked(ctx context.Context, folder string) ([]string, error) {
	listing, err := fileSystem.listLocked(folder)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, entry := range listing.Entries {
		if ctx.Err() != nil {
			return nil, failures.Wrap(failures.KindCanceled, "The operation was canceled", ctx.Err())
		}
		if entry.Kind == domain.EntryLink {
			continue
		}
		paths = append(paths, entry.Path)
		if entry.Kind == domain.EntryFolder {
			inside, err := fileSystem.collectLocked(ctx, entry.Path)
			if err != nil {
				return nil, err
			}
			paths = append(paths, inside...)
		}
	}
	return paths, nil
}

// Ping sends NOOP, which keeps the connection alive and tells when it
// dropped.
func (fileSystem *FileSystem) Ping(ctx context.Context) error {
	if err := fileSystem.acquire(ctx); err != nil {
		return err
	}
	defer fileSystem.release()
	if err := fileSystem.connection.NoOp(); err != nil {
		return mapError(err, "/", operationRead)
	}
	return nil
}

// Close sends QUIT and closes the connection. It does not wait for a
// transfer in progress, which it interrupts.
func (fileSystem *FileSystem) Close() error {
	fileSystem.logger.info("Disconnecting")
	return fileSystem.connection.Quit()
}

// The optional interfaces the FTP file system offers.
var (
	_ remote.FileSystem       = (*FileSystem)(nil)
	_ remote.PermissionSetter = (*FileSystem)(nil)
	_ remote.Hasher           = (*FileSystem)(nil)
	_ remote.Pinger           = (*FileSystem)(nil)
	_ remote.Atomic           = (*FileSystem)(nil)
)
