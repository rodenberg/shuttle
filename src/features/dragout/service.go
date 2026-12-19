// Package dragout lets entries of a pane be dragged out of the window, to
// Finder or the desktop. A web view cannot give the system files, so on macOS
// the drag is a native one: local entries travel as their files, remote ones
// as promises that are downloaded where they are dropped. Over the window the
// native drag takes no drop; it reports the pointer and the page handles the
// drop as it does its own drags.
package dragout

import (
	"context"
	"strings"
	"sync"
	"unsafe"

	"shuttle/src/domain"
	"shuttle/src/shared/failures"
)

// Downloader downloads a remote entry into a local folder through the
// transfer queue and returns once it is there.
type Downloader interface {
	DownloadInto(ctx context.Context, sessionID string, remotePath string, isFolder bool, folder string) error
}

// Publisher sends events to the page.
type Publisher interface {
	Publish(name string, payload any)
}

// Item is one dragged entry.
type Item struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	IsFolder bool   `json:"isFolder"`
}

// StartRequest starts a drag from a pane.
type StartRequest struct {
	// DragID names the drag in the events about it.
	DragID    string `json:"dragId"`
	SessionID string `json:"sessionId"`
	// Remote tells the items are on the server; local items are files.
	Remote bool   `json:"remote"`
	Items  []Item `json:"items"`
}

// Dependencies are what the service needs from the rest of the application.
type Dependencies struct {
	Downloader Downloader
	Publisher  Publisher
	// NativeWindow returns the window the drags start in; it is created after
	// the services.
	NativeWindow func() unsafe.Pointer
}

// Service starts native drags and keeps the promises of the remote ones.
type Service struct {
	dependencies Dependencies
	mutex        sync.Mutex
	drags        map[string]StartRequest
}

// current is the service the native callbacks reach: there is one window.
var (
	currentMutex sync.Mutex
	current      *Service
)

// NewService returns the service and routes the native callbacks to it.
func NewService(dependencies Dependencies) *Service {
	service := &Service{dependencies: dependencies, drags: map[string]StartRequest{}}
	currentMutex.Lock()
	current = service
	currentMutex.Unlock()
	return service
}

// Supported tells whether entries can be dragged out of the window here.
func (service *Service) Supported() bool {
	return nativeSupported
}

// Start begins a native drag from the mouse that is down in the window. It
// returns false when the drag could not start, for example because the
// button was released meanwhile.
func (service *Service) Start(request StartRequest) (bool, error) {
	if !nativeSupported {
		return false, nil
	}
	if request.DragID == "" || len(request.Items) == 0 {
		return false, failures.New(failures.KindInvalidInput, "Nothing to drag")
	}
	if request.Remote && request.SessionID == "" {
		return false, failures.New(failures.KindInvalidInput, "The drag names no session")
	}
	window := service.window()
	if window == nil {
		return false, nil
	}
	service.mutex.Lock()
	service.drags[request.DragID] = request
	service.mutex.Unlock()
	started := startNative(window, request)
	if !started {
		service.forget(request.DragID)
	}
	return started, nil
}

func (service *Service) window() unsafe.Pointer {
	if service.dependencies.NativeWindow == nil {
		return nil
	}
	return service.dependencies.NativeWindow()
}

func (service *Service) forget(dragID string) {
	service.mutex.Lock()
	delete(service.drags, dragID)
	service.mutex.Unlock()
}

func (service *Service) drag(dragID string) (StartRequest, bool) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	request, found := service.drags[dragID]
	return request, found
}

func (service *Service) publish(name string, payload any) {
	if service.dependencies.Publisher != nil {
		service.dependencies.Publisher.Publish(name, payload)
	}
}

// moved tells the page where the pointer is during a drag.
func (service *Service) moved(dragID string, x float64, y float64, inside bool) {
	service.publish(domain.EventDragOutMoved, domain.DragOutEvent{DragID: dragID, X: x, Y: y, Inside: inside})
}

// ended tells the page the drag is over and whether it was dropped on the
// window. A remote drag that another application accepted stays known until
// Finder asks for its promises; any other is forgotten at once.
func (service *Service) ended(dragID string, x float64, y float64, dropped bool, accepted bool, copy bool) {
	service.publish(domain.EventDragOutEnded, domain.DragOutEvent{DragID: dragID, X: x, Y: y, Inside: dropped, Dropped: dropped, Copy: copy})
	if request, found := service.drag(dragID); found && !(request.Remote && accepted) {
		service.forget(dragID)
	}
}

// writePromise downloads a promised entry into the folder Finder chose.
func (service *Service) writePromise(dragID string, remotePath string, folder string, isFolder bool) error {
	request, found := service.drag(dragID)
	if !found {
		return failures.New(failures.KindNotFound, "The drag is over")
	}
	if service.dependencies.Downloader == nil {
		return failures.New(failures.KindNotSupported, "Downloads are not available")
	}
	if !request.has(remotePath) {
		return failures.New(failures.KindInvalidInput, remotePath+" was not dragged")
	}
	return service.dependencies.Downloader.DownloadInto(context.Background(), request.SessionID, remotePath, isFolder, folder)
}

func (request StartRequest) has(path string) bool {
	for _, item := range request.Items {
		if item.Path == path {
			return true
		}
	}
	return false
}

// nameOf is the name an item shows in Finder: its own, or the last part of
// its path.
func nameOf(item Item) string {
	if name := strings.TrimSpace(item.Name); name != "" {
		return name
	}
	trimmed := strings.TrimRight(item.Path, "/")
	if index := strings.LastIndex(trimmed, "/"); index >= 0 {
		return trimmed[index+1:]
	}
	return trimmed
}

// callbacks reach the service from the native code.
func callbacks() *Service {
	currentMutex.Lock()
	defer currentMutex.Unlock()
	return current
}
