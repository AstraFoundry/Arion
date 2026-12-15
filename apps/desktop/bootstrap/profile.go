package bootstrap

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// DefaultDataDir is the profile directory the app and `arion mcp` share.
func DefaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, desktopProfile(mygo.IsDev())), nil
}

// desktopProfile separates mutable development state and OS credentials from releases.
func desktopProfile(development bool) string {
	if development {
		return "Arion Dev"
	}
	return "Arion"
}
