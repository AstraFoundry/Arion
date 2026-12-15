//go:build !darwin

package bootstrap

import (
	"arion.local/core/application"
	"arion.local/core/domain/ports"
)

func platformScreenGrabber() application.ScreenGrabber { return unsupportedScreen{} }

func startFrontAppWatch(func()) {}

func (a *App) memoryFocus() (ports.MemoryScope, bool) { return a.platformMemoryFocus() }
