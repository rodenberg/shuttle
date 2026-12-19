//go:build darwin && !ios && !purego

package dragout

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers
#include <stdlib.h>

int shuttleBeginDrag(void *windowPointer, char *dragID, int remote, int count, char **paths, char **names, int *folders);
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const nativeSupported = true

// startNative starts the AppKit dragging session on the main thread.
func startNative(window unsafe.Pointer, request StartRequest) bool {
	count := len(request.Items)
	paths := C.malloc(C.size_t(count) * C.size_t(unsafe.Sizeof(uintptr(0))))
	names := C.malloc(C.size_t(count) * C.size_t(unsafe.Sizeof(uintptr(0))))
	folders := C.malloc(C.size_t(count) * C.size_t(unsafe.Sizeof(C.int(0))))
	defer C.free(paths)
	defer C.free(names)
	defer C.free(folders)
	pathList := unsafe.Slice((**C.char)(paths), count)
	nameList := unsafe.Slice((**C.char)(names), count)
	folderList := unsafe.Slice((*C.int)(folders), count)
	for index, item := range request.Items {
		pathList[index] = C.CString(item.Path)
		nameList[index] = C.CString(nameOf(item))
		folderList[index] = 0
		if item.IsFolder {
			folderList[index] = 1
		}
	}
	defer func() {
		for index := range request.Items {
			C.free(unsafe.Pointer(pathList[index]))
			C.free(unsafe.Pointer(nameList[index]))
		}
	}()
	dragID := C.CString(request.DragID)
	defer C.free(unsafe.Pointer(dragID))
	remote := C.int(0)
	if request.Remote {
		remote = 1
	}
	return application.InvokeSyncWithResult(func() bool {
		return C.shuttleBeginDrag(window, dragID, remote, C.int(count), (**C.char)(paths), (**C.char)(names), (*C.int)(folders)) != 0
	})
}

//export shuttleDragMoved
func shuttleDragMoved(dragID *C.char, x C.double, y C.double, inside C.int) {
	if service := callbacks(); service != nil {
		service.moved(C.GoString(dragID), float64(x), float64(y), inside != 0)
	}
}

//export shuttleDragEnded
func shuttleDragEnded(dragID *C.char, x C.double, y C.double, dropped C.int, accepted C.int, copy C.int) {
	if service := callbacks(); service != nil {
		service.ended(C.GoString(dragID), float64(x), float64(y), dropped != 0, accepted != 0, copy != 0)
	}
}

// shuttleWritePromise downloads a promised entry and returns an error message
// the caller frees, or nil.
//
//export shuttleWritePromise
func shuttleWritePromise(dragID *C.char, path *C.char, folder *C.char, isFolder C.int) *C.char {
	service := callbacks()
	if service == nil {
		return C.CString("Shuttle is closing")
	}
	if err := service.writePromise(C.GoString(dragID), C.GoString(path), C.GoString(folder), isFolder != 0); err != nil {
		return C.CString(err.Error())
	}
	return nil
}
