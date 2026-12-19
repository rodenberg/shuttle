package sessions

import (
	"context"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// TransferTarget tells the transfer engine what a session connects to.
type TransferTarget struct {
	ConnectionID   string
	ConnectionName string
	Connection     domain.Connection
}

// DialForTransfer opens an extra connection for the transfer pool, never
// the browsing one, so browsing stays responsive. It uses the secrets and
// the keys the session already has; only a code prompt reaches the user.
// A closed tab's transfers still connect through its saved connection, or
// through what is kept of a quick connection.
//
//wails:ignore
func (service *Service) DialForTransfer(ctx context.Context, sessionID string, connectionID string) (remote.FileSystem, error) {
	if sessionID == LocalSessionID {
		return service.local, nil
	}
	session := service.liveOrQuick(sessionID)
	if session == nil && connectionID != "" {
		connection, err := service.dependencies.Connections.Connection(connectionID)
		if err != nil {
			return nil, err
		}
		trust := service.sharedTrustOf(connectionID)
		session = &live{connection: connection, secrets: trust.secrets, accepted: trust.accepted, cache: newListingCache()}
		session.session.ID = sessionID
		session.log = newSessionLog(sessionID, nil, service.logFile)
	}
	if session == nil {
		return nil, failures.New(failures.KindAuthenticationFailed, "This quick connection is closed. Connect to it again to continue.")
	}
	environment := service.environmentFor(session, true)
	session.mutex.Lock()
	connection := session.connection
	session.mutex.Unlock()
	return service.dependencies.Dialer.Dial(ctx, connection, environment)
}

func (service *Service) liveOrQuick(sessionID string) *live {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if session, found := service.sessions[sessionID]; found {
		return session
	}
	return service.quick[sessionID]
}

// TransferTargetOf names what a session is connected to, for the queue.
//
//wails:ignore
func (service *Service) TransferTargetOf(sessionID string) (TransferTarget, error) {
	if sessionID == LocalSessionID {
		return TransferTarget{ConnectionName: "This computer"}, nil
	}
	session := service.liveOrQuick(sessionID)
	if session == nil {
		return TransferTarget{}, failures.New(failures.KindNotFound, "This tab is closed")
	}
	state := session.snapshot()
	session.mutex.Lock()
	connection := session.connection
	session.mutex.Unlock()
	return TransferTarget{ConnectionID: state.ConnectionID, ConnectionName: state.Name, Connection: connection}, nil
}

// SessionLogger returns the log of a session, for the protocol lines of a
// failed transfer.
//
//wails:ignore
func (service *Service) SessionLogger(sessionID string) remote.Logger {
	session := service.liveOrQuick(sessionID)
	if session == nil {
		return remote.DiscardLogger{}
	}
	return session.log
}

// RecentLog returns the last lines of a session log.
//
//wails:ignore
func (service *Service) RecentLog(sessionID string, count int) []domain.LogLine {
	session := service.liveOrQuick(sessionID)
	if session == nil {
		return nil
	}
	lines := session.log.snapshot()
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return lines
}
