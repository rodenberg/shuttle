package sessions

import (
	"context"
	"sync"
	"time"

	"shuttle/src/domain"
	"shuttle/src/features/remote"
	"shuttle/src/shared/failures"
)

// listingLifetime is how long a listing is served from the cache.
const listingLifetime = 60 * time.Second

type cachedListing struct {
	listing domain.Listing
	at      time.Time
}

// listingCache keeps the first page of the folders a session listed.
type listingCache struct {
	mutex    sync.Mutex
	listings map[string]cachedListing
}

func newListingCache() *listingCache {
	return &listingCache{listings: map[string]cachedListing{}}
}

func (cache *listingCache) get(path string, now time.Time) (domain.Listing, bool) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cached, found := cache.listings[remote.Clean(path)]
	if !found || now.Sub(cached.at) > listingLifetime {
		return domain.Listing{}, false
	}
	return cached.listing, true
}

func (cache *listingCache) put(path string, listing domain.Listing, now time.Time) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cache.listings[remote.Clean(path)] = cachedListing{listing: listing, at: now}
}

func (cache *listingCache) forget(path string) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	delete(cache.listings, remote.Clean(path))
}

func (cache *listingCache) clear() {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cache.listings = map[string]cachedListing{}
}

// ListRequest asks for one page of a folder.
type ListRequest struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
	Token     string `json:"token"`
	// Fresh skips the cache.
	Fresh bool `json:"fresh"`
}

// List returns one page of a folder of a session, or of the local disk.
// The first page is served from a cache of 60 seconds unless Fresh.
func (service *Service) List(request ListRequest) (domain.Listing, error) {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	if request.SessionID == LocalSessionID {
		return service.local.List(ctx, request.Path, "")
	}
	session, err := service.find(request.SessionID)
	if err != nil {
		return domain.Listing{}, err
	}
	if request.Token == "" && !request.Fresh {
		if listing, found := session.cache.get(request.Path, service.now()); found {
			return listing, nil
		}
	}
	var listing domain.Listing
	err = service.withRetry(ctx, session, func(fileSystem remote.FileSystem) error {
		var listErr error
		listing, listErr = fileSystem.List(ctx, request.Path, request.Token)
		return listErr
	})
	if err != nil {
		return domain.Listing{}, err
	}
	if listing.Entries == nil {
		listing.Entries = []domain.Entry{}
	}
	if request.Token == "" {
		session.cache.put(request.Path, listing, service.now())
	}
	return listing, nil
}

// Stat describes one entry of a session or of the local disk.
func (service *Service) Stat(sessionID string, path string) (domain.Entry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), service.operationTimeout())
	defer cancel()
	var entry domain.Entry
	err := service.run(ctx, sessionID, true, func(fileSystem remote.FileSystem) error {
		var statErr error
		entry, statErr = fileSystem.Stat(ctx, path)
		return statErr
	})
	return entry, err
}

// run calls an operation on the file system of a session, the local disk
// for "local", one at a time per session. Idempotent operations are retried
// once after a reconnection.
func (service *Service) run(ctx context.Context, sessionID string, idempotent bool, operation func(remote.FileSystem) error) error {
	if sessionID == LocalSessionID {
		return operation(service.local)
	}
	session, err := service.find(sessionID)
	if err != nil {
		return err
	}
	if idempotent {
		return service.withRetry(ctx, session, operation)
	}
	return service.once(ctx, session, operation)
}

func (service *Service) once(ctx context.Context, session *live, operation func(remote.FileSystem) error) error {
	session.mutex.Lock()
	fileSystem := session.fileSystem
	state := session.session.State
	session.mutex.Unlock()
	if fileSystem == nil {
		if state == domain.SessionConnecting || state == domain.SessionReconnecting {
			waited, err := service.waitConnected(ctx, session)
			if err != nil {
				return err
			}
			fileSystem = waited
		} else {
			return failures.New(failures.KindConnectionLost, "Disconnected. Reconnect to continue.")
		}
	}
	session.operation.Lock()
	err := operation(fileSystem)
	session.operation.Unlock()
	if failures.Is(err, failures.KindConnectionLost) {
		service.dropAndReconnect(session, fileSystem)
	}
	return err
}

func (service *Service) withRetry(ctx context.Context, session *live, operation func(remote.FileSystem) error) error {
	err := service.once(ctx, session, operation)
	if !failures.Is(err, failures.KindConnectionLost) {
		return err
	}
	if _, waitErr := service.waitConnected(ctx, session); waitErr != nil {
		return err
	}
	return service.once(ctx, session, operation)
}

// operationTimeout bounds one browsing operation.
func (service *Service) operationTimeout() time.Duration {
	const allowance = 2
	return service.preferences().timeout() * allowance
}

// changedFolder forgets a folder's listing and tells the panes.
func (service *Service) changedFolder(sessionID string, folder string) {
	if sessionID != LocalSessionID {
		if session, err := service.find(sessionID); err == nil {
			session.cache.forget(folder)
		}
	}
	service.publish(domain.EventListingChanged, domain.ListingChangedEvent{SessionID: sessionID, Path: folder})
}

// FolderChanged is called by other features (transfers, editing) after they
// changed a folder of a session.
//
//wails:ignore
func (service *Service) FolderChanged(sessionID string, folder string) {
	service.changedFolder(sessionID, folder)
}
