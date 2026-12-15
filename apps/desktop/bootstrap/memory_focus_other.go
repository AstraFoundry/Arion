//go:build !darwin && !windows

package bootstrap

import "arion.local/core/domain/ports"

func (a *App) platformMemoryFocus() (ports.MemoryScope, bool) {
	return ports.MemoryScope{}, false
}
