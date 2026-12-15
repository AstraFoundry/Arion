package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

// ScreenFault is a grabber failure with a stable code. Context cancellation
// stays a context error so the caller can drop the attempt.
type ScreenFault struct{ Code ScreenCode }

func (e ScreenFault) Error() string {
	if e.Code == "" {
		return "screen"
	}
	return string(e.Code)
}

// ScreenCode is a stable capture failure. Empty means the text was stored.
type ScreenCode string

const (
	ScreenOff         ScreenCode = "OFF"
	ScreenPermission  ScreenCode = "PERMISSION"
	ScreenSecureInput ScreenCode = "SECURE_INPUT"
	ScreenExcluded    ScreenCode = "EXCLUDED"
	ScreenNoWindow    ScreenCode = "NO_WINDOW"
	ScreenOCR         ScreenCode = "OCR"
	ScreenNoText      ScreenCode = "NO_TEXT"
	ScreenUnsupported ScreenCode = "UNSUPPORTED"
)

// ScreenWindow is the frontmost window at one moment. WindowID distinguishes
// windows of one app. Pixels are never part of this value.
type ScreenWindow struct {
	AppID    string
	AppName  string
	WindowID uint64
	Secure   bool
	Own      bool
	Known    bool
}

// ScreenImage is an opaque handle to pixels the grabber still owns.
type ScreenImage struct{ Token uint64 }

// ScreenGrabber acquires one window image and reads it. Implementations
// keep pixels in memory, release them on Release, and never write or log them.
type ScreenGrabber interface {
	Supported() bool
	Permitted() bool
	Front() (ScreenWindow, bool)
	Capture(context.Context, uint64) (ScreenImage, error)
	Recognize(context.Context, ScreenImage) (string, error)
	Release(ScreenImage)
}

// ScreenCapture recognizes one frontmost window and stores the text through
// the evidence capture service. It does not wait on the network.
type ScreenCapture struct {
	Grab  ScreenGrabber
	Store *CaptureService
}

// Run returns the recognized character count. A non-empty code stored nothing.
// A cancelled ctx stores nothing and returns that error with an empty code.
func (s ScreenCapture) Run(ctx context.Context, prefs MemoryPreferences, targets []ports.MemoryTarget) (int, ScreenCode, error) {
	grab := s.Grab
	if grab == nil || !grab.Supported() {
		return 0, ScreenUnsupported, nil
	}
	if !prefs.SourceOn(MemorySourceScreen) {
		return 0, ScreenOff, nil
	}
	if !grab.Permitted() {
		return 0, ScreenPermission, nil
	}
	window, ok := grab.Front()
	if !ok {
		return 0, ScreenNoWindow, nil
	}
	if code := screenRefusal(prefs, window); code != "" {
		return 0, code, nil
	}
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}
	image, err := grab.Capture(ctx, window.WindowID)
	if err != nil {
		return screenFault(ctx, err)
	}
	defer grab.Release(image)
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}
	if !sameScreen(grab, window) {
		return 0, ScreenNoWindow, nil
	}
	text, err := grab.Recognize(ctx, image)
	if err != nil {
		return screenFault(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return 0, "", err
	}
	if !sameScreen(grab, window) {
		return 0, ScreenNoWindow, nil
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, ScreenNoText, nil
	}
	_, err = s.Store.Capture(ctx, prefs, CaptureEvent{
		Reason: CaptureScreenRequested,
		Evidence: domain.Evidence{
			SourceKind: domain.EvidenceScreen, AppID: window.AppID, AppName: window.AppName, Text: text,
		},
	}, targets)
	if err != nil {
		return 0, "", err
	}
	return utf8.RuneCountInString(text), "", nil
}

func screenRefusal(prefs MemoryPreferences, window ScreenWindow) ScreenCode {
	if window.Own {
		return ScreenExcluded
	}
	if window.Secure {
		return ScreenSecureInput
	}
	if window.WindowID == 0 {
		return ScreenNoWindow
	}
	if !window.Known || window.AppID == "" || domain.ContextDenied(window.AppID) || slices.Contains(prefs.ExcludedApps, window.AppID) {
		return ScreenExcluded
	}
	return ""
}

func screenFault(ctx context.Context, err error) (int, ScreenCode, error) {
	if ctx.Err() != nil {
		return 0, "", ctx.Err()
	}
	var fault ScreenFault
	if errors.As(err, &fault) && fault.Code != "" {
		return 0, fault.Code, nil
	}
	return 0, ScreenOCR, nil
}

func sameScreen(grab ScreenGrabber, window ScreenWindow) bool {
	now, ok := grab.Front()
	return ok && now.WindowID == window.WindowID && now.AppID == window.AppID && now.Own == window.Own
}
