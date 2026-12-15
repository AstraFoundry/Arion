//go:build darwin

package macos

/*
#cgo LDFLAGS: -framework ScreenCaptureKit
#include <stdlib.h>
#include "context.h"
*/
import "C"

import (
	"sync"
	"unsafe"

	"arion.local/core/domain"
)

var frontAppWatch struct {
	sync.Mutex
	sink func()
}

//export arionFrontAppChanged
func arionFrontAppChanged() {
	frontAppWatch.Lock()
	sink := frontAppWatch.sink
	frontAppWatch.Unlock()
	if sink != nil {
		sink()
	}
}

// WatchFrontApp calls sink on a later frontmost-app change. sink must not block.
func WatchFrontApp(sink func()) {
	frontAppWatch.Lock()
	frontAppWatch.sink = sink
	frontAppWatch.Unlock()
	C.arion_focus_watch()
}

// ScreenFront is the frontmost window's identity. It captures no pixels.
type ScreenFront struct {
	AppID    string
	AppName  string
	WindowID uint64
	Secure   bool
	Own      bool
	Known    bool
}

// ScreenFrontWindow resolves the focused window to an identifier.
func ScreenFrontWindow() (ScreenFront, bool) {
	var native C.arion_screen_window
	if C.arion_screen_front(&native) != C.ARION_SCREEN_OK {
		return ScreenFront{}, false
	}
	return ScreenFront{
		AppID: C.GoString(&native.bundle[0]), AppName: C.GoString(&native.app_name[0]),
		WindowID: uint64(native.window_id), Secure: native.secure == 1, Own: native.own == 1, Known: native.known == 1,
	}, true
}

// CaptureScreenWindow retains one in-memory image of windowID.
func CaptureScreenWindow(windowID uint64) (unsafe.Pointer, error) {
	var image unsafe.Pointer
	switch C.arion_screen_capture(C.uint(windowID), &image) {
	case C.ARION_SCREEN_OK:
		return image, nil
	case C.ARION_SCREEN_PERMISSION:
		return nil, domain.Fail(domain.CodePermissionDenied, "screen recording")
	case C.ARION_SCREEN_NO_WINDOW:
		return nil, domain.Fail(domain.CodeTargetChanged, "screen window")
	default:
		return nil, domain.Fail(domain.CodeTargetUnsupported, "screen capture")
	}
}

// ReleaseScreenWindow frees a captured image. It is safe on nil.
func ReleaseScreenWindow(image unsafe.Pointer) { C.arion_screen_release(image) }

// RecognizeScreenWindow reads text from an image still in memory.
func RecognizeScreenWindow(image unsafe.Pointer) (string, error) {
	if image == nil {
		return "", domain.Fail(domain.CodeTargetUnsupported, "screen image")
	}
	var out *C.char
	var ms C.double
	status := C.arion_screen_recognize(image, &out, &ms)
	text := ""
	if out != nil {
		text = C.GoString(out)
		C.free(unsafe.Pointer(out))
	}
	if status != C.ARION_CONTEXT_OK {
		return "", domain.Fail(domain.CodeTargetUnsupported, "screen text")
	}
	return text, nil
}
