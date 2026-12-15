//go:build windows

package bootstrap

import (
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/windows"
)

func (a *App) platformMemoryFocus() (ports.MemoryScope, bool) {
	id, _, own, secure := windows.ForegroundMemoryApp()
	if own || secure || id == "" {
		return ports.MemoryScope{}, false
	}
	return ports.MemoryScope{AppID: id}, true
}
