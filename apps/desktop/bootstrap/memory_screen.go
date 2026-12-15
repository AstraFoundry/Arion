package bootstrap

import (
	"context"
	goruntime "runtime"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/desktop/ui/shared/runtime"
	"github.com/egoist/mygo"
)

type unsupportedScreen struct{}

func (unsupportedScreen) Supported() bool { return false }
func (unsupportedScreen) Permitted() bool { return true }
func (unsupportedScreen) Front() (application.ScreenWindow, bool) {
	return application.ScreenWindow{}, false
}
func (unsupportedScreen) Capture(context.Context, uint64) (application.ScreenImage, error) {
	return application.ScreenImage{}, application.ScreenFault{Code: application.ScreenUnsupported}
}
func (unsupportedScreen) Recognize(context.Context, application.ScreenImage) (string, error) {
	return "", application.ScreenFault{Code: application.ScreenUnsupported}
}
func (unsupportedScreen) Release(application.ScreenImage) {}

func (a *App) screenGrabber() application.ScreenGrabber {
	if a.portal != nil && a.portal.screen != nil {
		return a.portal.screen
	}
	return platformScreenGrabber()
}

func (a *App) projectScreenUnsupported() {
	a.state.Memory.Capture.Access = true
	status := a.state.Memory.Source(runtime.MemorySourceScreen)
	status.Failure = runtime.MemoryCodeUnsupported
	a.projectMemorySource(status)
}

func (a *App) finishScreen(code string) {
	a.state.Memory.Capture.Phase = runtime.MemoryCaptureFailed
	a.state.Memory.Capture.Failure = code
	a.state.Memory.Capture.Characters = 0
}

func (a *App) invalidateScreenCapture() {
	m := a.portal
	if m == nil || a.state.Memory.Capture.Phase != runtime.MemoryCaptureCapturing {
		return
	}
	m.screenEpoch++
	if work := m.sourceWork[runtime.MemorySourceScreen]; work.cancel != nil {
		work.cancel()
	}
	ctx, cancel := context.WithCancel(m.capturing)
	m.sourceWork[runtime.MemorySourceScreen] = memorySourceWork{ctx: ctx, cancel: cancel}
	a.finishScreen(runtime.MemoryCodeNoWindow)
}

func (a *App) captureScreenText() {
	m := a.portal
	if m == nil {
		a.finishScreen(runtime.MemoryCodeOff)
		return
	}
	grab := a.screenGrabber()
	if !grab.Supported() {
		a.projectScreenUnsupported()
		a.recordMemoryFailure("capture", runtime.MemorySourceScreen, "", memoryFailure(runtime.MemoryCodeUnsupported))
		a.finishScreen(runtime.MemoryCodeUnsupported)
		return
	}
	if m.capture == nil {
		a.recordMemoryFailure("capture", runtime.MemorySourceScreen, "", memoryFailure(runtime.MemoryCodeOff))
		a.finishScreen(runtime.MemoryCodeOff)
		return
	}
	prefs := a.state.Preferences.Memory
	a.state.Memory.Capture.Access = grab.Permitted()
	if !prefs.SourceOn(application.MemorySourceScreen) {
		a.recordMemoryFailure("capture", runtime.MemorySourceScreen, "", memoryFailure(runtime.MemoryCodeOff))
		a.finishScreen(runtime.MemoryCodeOff)
		return
	}
	m.screenEpoch++
	epoch := m.screenEpoch
	ctx := m.sourceWork[runtime.MemorySourceScreen].ctx
	targets := a.memoryCaptureTargets(domain.EvidenceScreen)
	a.state.Memory.Capture.Phase = runtime.MemoryCaptureCapturing
	a.state.Memory.Capture.Failure = ""
	a.state.Memory.Capture.Characters = 0
	go func() {
		chars, code, err := (application.ScreenCapture{Grab: grab, Store: m.capture}).Run(ctx, prefs, targets)
		a.post(func() {
			if epoch != m.screenEpoch {
				return
			}
			a.state.Memory.Capture.Access = grab.Permitted()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				logged := a.recordMemoryFailure("capture", runtime.MemorySourceScreen, "", err)
				if logged == "" {
					logged = runtime.MemoryCodeStoreIO
				}
				a.finishScreen(memoryStoreCode(logged))
				return
			}
			if code != "" {
				if code == application.ScreenPermission {
					actions{a}.RequestScreenRecording()
					a.state.Memory.Capture.Access = a.platform.ScreenRecording() == runtime.ConsentGranted
				}
				a.recordMemoryFailure("capture", runtime.MemorySourceScreen, "", memoryFailure(code))
				a.finishScreen(string(code))
				return
			}
			a.state.Memory.Capture.Phase = runtime.MemoryCaptureSaved
			a.state.Memory.Capture.Failure = ""
			a.state.Memory.Capture.Characters = chars
			a.memoryEvidenceChanged()
		})
	}()
}

func memoryCaptureAccelerator(p application.Preferences, recording string) (string, bool) {
	key, ok := application.ClipboardShortcutKey(runtimeGOOS(), p.Memory.CaptureShortcut)
	if !ok {
		return "", false
	}
	if recording != "" || application.HoldKeysConflict(key, p.HoldKey) || application.HoldKeysConflict(key, p.SecondHoldKey) || application.HoldKeysConflict(key, p.TranslateKey) {
		return "", false
	}
	if clip, ok := application.ClipboardShortcutKey(runtimeGOOS(), p.Clipboard.Shortcut); ok && p.Clipboard.Enabled && application.HoldKeysConflict(key, clip) {
		return "", false
	}
	return clipboardAccelerator(key), true
}

func runtimeGOOS() string { return goruntime.GOOS }

func (a *App) registerMemoryCaptureShortcut() {
	m := a.portal
	if m == nil {
		return
	}
	if m.screenShortcut != "" {
		mygo.GlobalShortcut.Unregister(m.screenShortcut)
		m.screenShortcut = ""
	}
	accelerator, ok := memoryCaptureAccelerator(a.state.Preferences, a.state.Hold.Recording)
	if !ok {
		return
	}
	if err := mygo.GlobalShortcut.Register(accelerator, func() {
		a.post(a.captureScreenText)
	}); err != nil {
		a.recordMemoryFailure("capture", runtime.MemorySourceScreen, "", err)
		return
	}
	m.screenShortcut = accelerator
}
