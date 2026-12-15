//go:build darwin

package bootstrap

import (
	"context"
	"sync"
	"unsafe"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/macos"
)

func platformScreenGrabber() application.ScreenGrabber { return &darwinScreen{} }

func startFrontAppWatch(sink func()) { macos.WatchFrontApp(sink) }

func (a *App) memoryFocus() (ports.MemoryScope, bool) {
	front, ok := macos.ScreenFrontWindow()
	if !ok || front.Own || front.Secure || !front.Known || front.AppID == "" {
		return ports.MemoryScope{}, false
	}
	_, _, site := macos.SelectionSource()
	return ports.MemoryScope{AppID: front.AppID, Host: site}, true
}

type darwinScreen struct {
	mu     sync.Mutex
	images map[uint64]unsafe.Pointer
	next   uint64
}

func (*darwinScreen) Supported() bool { return true }
func (*darwinScreen) Permitted() bool {
	return macos.Permissions{}.ScreenRecording() == macos.AuthGranted
}

func (*darwinScreen) Front() (application.ScreenWindow, bool) {
	front, ok := macos.ScreenFrontWindow()
	if !ok {
		return application.ScreenWindow{}, false
	}
	return application.ScreenWindow{
		AppID: front.AppID, AppName: front.AppName, WindowID: front.WindowID,
		Secure: front.Secure, Own: front.Own, Known: front.Known,
	}, true
}

func (g *darwinScreen) Capture(ctx context.Context, windowID uint64) (application.ScreenImage, error) {
	if err := ctx.Err(); err != nil {
		return application.ScreenImage{}, err
	}
	image, err := macos.CaptureScreenWindow(windowID)
	if err != nil {
		return application.ScreenImage{}, screenFault(err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.images == nil {
		g.images = map[uint64]unsafe.Pointer{}
	}
	g.next++
	g.images[g.next] = image
	return application.ScreenImage{Token: g.next}, nil
}

func (g *darwinScreen) Recognize(ctx context.Context, image application.ScreenImage) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	g.mu.Lock()
	pixels := g.images[image.Token]
	g.mu.Unlock()
	text, err := macos.RecognizeScreenWindow(pixels)
	if err != nil {
		return "", screenFault(err)
	}
	return text, nil
}

func (g *darwinScreen) Release(image application.ScreenImage) {
	g.mu.Lock()
	pixels := g.images[image.Token]
	delete(g.images, image.Token)
	g.mu.Unlock()
	macos.ReleaseScreenWindow(pixels)
}

func screenFault(err error) error {
	switch domain.CodeOf(err) {
	case domain.CodePermissionDenied:
		return application.ScreenFault{Code: application.ScreenPermission}
	case domain.CodeTargetChanged:
		return application.ScreenFault{Code: application.ScreenNoWindow}
	default:
		return application.ScreenFault{Code: application.ScreenOCR}
	}
}
