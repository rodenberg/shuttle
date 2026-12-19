//go:build !darwin || ios || purego

package dragout

import "unsafe"

// Elsewhere the page keeps its own drags, which stay inside the window.
const nativeSupported = false

func startNative(unsafe.Pointer, StartRequest) bool { return false }
