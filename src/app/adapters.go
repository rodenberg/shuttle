package app

import (
	"context"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/connections"
	"shuttle/src/features/remote"
	"shuttle/src/features/remote/ftp"
	"shuttle/src/features/remote/s3"
	"shuttle/src/features/remote/sftp"
	"shuttle/src/features/sessions"
	"shuttle/src/features/transfers"
	"shuttle/src/shared/failures"
)

// protocolDialer opens the adapter of a connection's protocol.
func protocolDialer() remote.Dialer {
	return remote.DialerFunc(func(ctx context.Context, connection domain.Connection, environment remote.Environment) (remote.FileSystem, error) {
		switch connection.Protocol {
		case domain.ProtocolSFTP:
			return sftp.Dial(ctx, connection, environment)
		case domain.ProtocolFTP:
			return ftp.Dial(ctx, connection, environment)
		case domain.ProtocolS3:
			return s3.Dial(ctx, connection, environment)
		}
		return nil, failures.New(failures.KindNotSupported, "Unknown protocol "+string(connection.Protocol))
	})
}

// connectionSource gives the sessions the saved connections.
type connectionSource struct {
	connections *connections.Service
}

func (source connectionSource) Connection(identifier string) (domain.Connection, error) {
	return source.connections.Connection(identifier)
}

func (source connectionSource) SecretOf(identifier string, name string) (string, bool) {
	return source.connections.Vault().SecretOf(identifier, name)
}

func (source connectionSource) RememberSecret(identifier string, name string, value string) error {
	return source.connections.Vault().RememberSecret(identifier, name, value)
}

func (source connectionSource) MarkConnected(identifier string) {
	source.connections.MarkConnected(identifier)
}

func (source connectionSource) SetPlainFTP(identifier string) error {
	connection, err := source.connections.Connection(identifier)
	if err != nil {
		return err
	}
	if connection.FTP == nil {
		return nil
	}
	connection.FTP.Encryption = domain.FTPEncryptionNone
	_, err = source.connections.SaveConnection(connection, connections.Secrets{})
	return err
}

// deletionListener closes the sessions and cancels the transfers of a
// deleted connection.
type deletionListener struct {
	sessions  *sessions.Service
	transfers *transfers.Service
}

func (listener deletionListener) ConnectionDeleted(identifier string) {
	listener.transfers.CancelConnection(identifier)
	listener.sessions.CloseConnection(identifier)
}

// transferSessions gives the transfer engine its connections.
type transferSessions struct {
	sessions *sessions.Service
}

func (adapter transferSessions) DialForTransfer(ctx context.Context, sessionID string, connectionID string) (remote.FileSystem, error) {
	return adapter.sessions.DialForTransfer(ctx, sessionID, connectionID)
}

func (adapter transferSessions) TargetOf(sessionID string) (transfers.Target, error) {
	target, err := adapter.sessions.TransferTargetOf(sessionID)
	if err != nil {
		return transfers.Target{}, err
	}
	result := transfers.Target{ConnectionID: target.ConnectionID, ConnectionName: target.ConnectionName, MaximumTransfers: target.Connection.MaximumTransfers}
	switch {
	case target.Connection.SFTP != nil:
		result.TemporaryName = target.Connection.SFTP.UploadUnderTemporaryName
	case target.Connection.FTP != nil:
		result.TemporaryName = target.Connection.FTP.UploadUnderTemporaryName
	}
	return result, nil
}

func (adapter transferSessions) FolderChanged(sessionID string, folder string) {
	adapter.sessions.FolderChanged(sessionID, folder)
}

func (adapter transferSessions) AddTransferredBytes(sessionID string, uploaded int64, downloaded int64) {
	adapter.sessions.AddTransferredBytes(sessionID, uploaded, downloaded)
}

func (adapter transferSessions) RecentLog(sessionID string, count int) []domain.LogLine {
	return adapter.sessions.RecentLog(sessionID, count)
}

// editingTransfers moves edited files through the queue.
type editingTransfers struct {
	sessions  *sessions.Service
	transfers *transfers.Service
}

func (adapter editingTransfers) Download(ctx context.Context, sessionID string, remotePath string, localPath string) (domain.Entry, error) {
	entry, err := adapter.sessions.Stat(sessionID, remotePath)
	if err != nil {
		return domain.Entry{}, err
	}
	_, identifiers, err := adapter.transfers.QueuePairs(transfers.PairsRequest{
		SessionID: sessionID, Direction: domain.DirectionDownload, Origin: domain.OriginEdit, Policy: domain.ConflictOverwrite,
		Pairs: []transfers.Pair{{Source: remotePath, Destination: localPath}},
	})
	if err != nil {
		return domain.Entry{}, err
	}
	_, err = adapter.transfers.Wait(ctx, identifiers[0])
	return entry, err
}

func (adapter editingTransfers) Upload(ctx context.Context, sessionID string, localPath string, remotePath string) error {
	_, identifiers, err := adapter.transfers.QueuePairs(transfers.PairsRequest{
		SessionID: sessionID, Direction: domain.DirectionUpload, Origin: domain.OriginEdit, Policy: domain.ConflictOverwrite,
		Pairs: []transfers.Pair{{Source: localPath, Destination: remotePath}},
	})
	if err != nil {
		return err
	}
	_, err = adapter.transfers.Wait(ctx, identifiers[0])
	return err
}

func (adapter editingTransfers) Stat(sessionID string, remotePath string) (domain.Entry, error) {
	return adapter.sessions.Stat(sessionID, remotePath)
}

func (adapter editingTransfers) SessionName(sessionID string) (string, string) {
	session, err := adapter.sessions.Session(sessionID)
	if err != nil {
		return "", ""
	}
	return session.ConnectionID, session.Name
}

// dragDownloads downloads what is dragged out of a remote pane to Finder.
type dragDownloads struct {
	transfers *transfers.Service
}

func (adapter dragDownloads) DownloadInto(ctx context.Context, sessionID string, remotePath string, isFolder bool, folder string) error {
	batchID, err := adapter.transfers.Download(transfers.DownloadRequest{
		SessionID: sessionID, LocalFolder: folder, Origin: domain.OriginDrag,
		Targets: []transfers.DownloadTarget{{Path: remotePath, IsFolder: isFolder}},
	})
	if err != nil {
		return err
	}
	return adapter.transfers.WaitBatch(ctx, batchID)
}

// comparePorts gives the comparison its connections and its actions.
type comparePorts struct {
	sessions  *sessions.Service
	transfers *transfers.Service
}

func (adapter comparePorts) Open(ctx context.Context, sessionID string) (remote.FileSystem, func(), error) {
	target, err := adapter.sessions.TransferTargetOf(sessionID)
	if err != nil {
		return nil, nil, err
	}
	fileSystem, err := adapter.sessions.DialForTransfer(ctx, sessionID, target.ConnectionID)
	if err != nil {
		return nil, nil, err
	}
	return fileSystem, func() { fileSystem.Close() }, nil
}

func (adapter comparePorts) Queue(sessionID string, direction string, pairs [][2]string) (string, error) {
	request := transfers.PairsRequest{SessionID: sessionID, Direction: direction, Origin: domain.OriginSync, Policy: domain.ConflictOverwrite}
	for _, pair := range pairs {
		request.Pairs = append(request.Pairs, transfers.Pair{Source: pair[0], Destination: pair[1]})
	}
	batchID, _, err := adapter.transfers.QueuePairs(request)
	return batchID, err
}

func (adapter comparePorts) Delete(sessionID string, paths []string) (string, error) {
	targets := make([]sessions.Target, 0, len(paths))
	for _, path := range paths {
		targets = append(targets, sessions.Target{Path: path})
	}
	return adapter.sessions.Delete(sessionID, targets)
}

var _ = time.Second
