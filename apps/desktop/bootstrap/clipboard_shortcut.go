package bootstrap

import (
	"runtime"
	"strings"

	"arion.local/core/application"
)

// clipboardAccelerator maps the recorder's physical key names to the native
// global-shortcut transport. Validation happens before this translation.
func clipboardAccelerator(key application.HoldKey) string {
	parts := strings.Split(string(key), "+")
	names := map[string]string{
		"page_up": "PageUp", "page_down": "PageDown",
		"minus": "-", "equal": "=", "comma": ",", "period": ".",
		"slash": "/", "semicolon": ";", "quote": "'", "bracket_left": "[",
		"bracket_right": "]", "backslash": "\\", "grave": "`",
	}
	if name, ok := names[parts[len(parts)-1]]; ok {
		parts[len(parts)-1] = name
	}
	return strings.Join(parts, "+")
}

func (a *App) clipboardKeyConflicts(key application.HoldKey) bool {
	p := a.state.Preferences
	if assigned, ok := application.ClipboardShortcutKey(runtime.GOOS, p.Clipboard.Shortcut); ok && application.HoldKeysConflict(key, assigned) {
		return true
	}
	capture, ok := application.ClipboardShortcutKey(runtime.GOOS, p.Memory.CaptureShortcut)
	return ok && application.HoldKeysConflict(key, capture)
}
