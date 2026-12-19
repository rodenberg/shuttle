package transfers

import (
	"context"
	"sync"
	"time"

	"shuttle/src/features/remote"
)

// idleLifetime is how long an unused transfer connection stays open.
const idleLifetime = 60 * time.Second

type idleConnection struct {
	fileSystem remote.FileSystem
	since      time.Time
}

// pool keeps transfer connections open between transfers, so a batch of
// many small files does not reconnect for each file.
type pool struct {
	dial func(ctx context.Context, sessionID string, connectionID string) (remote.FileSystem, error)
	now  func() time.Time

	mutex sync.Mutex
	idle  map[string][]idleConnection
	// limits lowers the transfers at once of a connection whose server
	// refused more connections.
	limits map[string]int
}

func newPool(dial func(ctx context.Context, sessionID string, connectionID string) (remote.FileSystem, error)) *pool {
	return &pool{dial: dial, now: time.Now, idle: map[string][]idleConnection{}, limits: map[string]int{}}
}

func poolKey(sessionID string, connectionID string) string {
	return sessionID + "|" + connectionID
}

// acquire returns an idle connection or opens one.
func (pool *pool) acquire(ctx context.Context, sessionID string, connectionID string) (remote.FileSystem, error) {
	key := poolKey(sessionID, connectionID)
	pool.mutex.Lock()
	if idle := pool.idle[key]; len(idle) > 0 {
		connection := idle[len(idle)-1]
		pool.idle[key] = idle[:len(idle)-1]
		pool.mutex.Unlock()
		return connection.fileSystem, nil
	}
	pool.mutex.Unlock()
	return pool.dial(ctx, sessionID, connectionID)
}

// release keeps a healthy connection for the next transfer, or closes it.
func (pool *pool) release(sessionID string, connectionID string, fileSystem remote.FileSystem, healthy bool) {
	if fileSystem == nil {
		return
	}
	if !healthy {
		fileSystem.Close()
		return
	}
	key := poolKey(sessionID, connectionID)
	pool.mutex.Lock()
	pool.idle[key] = append(pool.idle[key], idleConnection{fileSystem: fileSystem, since: pool.now()})
	pool.mutex.Unlock()
}

// closeIdle closes the connections unused for longer than the lifetime.
func (pool *pool) closeIdle() {
	pool.mutex.Lock()
	closing := []remote.FileSystem{}
	for key, connections := range pool.idle {
		kept := connections[:0]
		for _, connection := range connections {
			if pool.now().Sub(connection.since) > idleLifetime {
				closing = append(closing, connection.fileSystem)
			} else {
				kept = append(kept, connection)
			}
		}
		pool.idle[key] = kept
	}
	pool.mutex.Unlock()
	for _, fileSystem := range closing {
		fileSystem.Close()
	}
}

// closeAll closes every idle connection.
func (pool *pool) closeAll() {
	pool.mutex.Lock()
	idle := pool.idle
	pool.idle = map[string][]idleConnection{}
	pool.mutex.Unlock()
	for _, connections := range idle {
		for _, connection := range connections {
			connection.fileSystem.Close()
		}
	}
}

// lower sets a lower limit for a connection; it returns true the first
// time, so the user is told once.
func (pool *pool) lower(sessionID string, connectionID string, limit int) bool {
	pool.mutex.Lock()
	defer pool.mutex.Unlock()
	key := poolKey(sessionID, connectionID)
	_, already := pool.limits[key]
	if existing, found := pool.limits[key]; !found || limit < existing {
		pool.limits[key] = max(1, limit)
	}
	return !already
}

func (pool *pool) limit(sessionID string, connectionID string) (int, bool) {
	pool.mutex.Lock()
	defer pool.mutex.Unlock()
	limit, found := pool.limits[poolKey(sessionID, connectionID)]
	return limit, found
}
