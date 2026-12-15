//go:build !windows

package memorymcp

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
)

// SocketPath is the per-user socket in the app data directory.
func SocketPath(dataDir string) (string, error) {
	if dataDir == "" {
		return "", errors.New("PORT")
	}
	return filepath.Join(dataDir, "memory-mcp.sock"), nil
}

// Listen binds a Unix socket and restricts it to the current user.
func Listen(path string) (net.Listener, error) {
	// sockaddr_un sun_path holds 104 bytes on macOS, including the NUL.
	if len(path) == 0 || len(path) >= 104 {
		return nil, errors.New("PORT")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	old := syscall.Umask(0o077)
	ln, err := net.Listen("unix", path)
	syscall.Umask(old)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		os.Remove(path)
		return nil, err
	}
	return &userSocket{Listener: ln, path: path}, nil
}

// Dial connects to the running app's socket.
func Dial(path string) (net.Conn, error) {
	return net.Dial("unix", path)
}

type userSocket struct {
	net.Listener
	path string
}

func (s *userSocket) Close() error {
	err := s.Listener.Close()
	if errors.Is(err, net.ErrClosed) {
		err = nil
	}
	removeErr := os.Remove(s.path)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}
	return errors.Join(err, removeErr)
}

func dialContext(ctx context.Context, path string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", path)
}
