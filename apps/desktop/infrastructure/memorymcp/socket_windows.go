//go:build windows

package memorymcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SocketPath is a per-user named pipe. The data directory is hashed into the
// name so development and release profiles do not share a pipe.
func SocketPath(dataDir string) (string, error) {
	if dataDir == "" {
		return "", errors.New("PORT")
	}
	sid, err := currentSID()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(dataDir))
	return `\\.\pipe\Arion.Memory.` + sid + "." + hex.EncodeToString(sum[:8]), nil
}

// Listen creates a named pipe whose ACL grants the current user only.
func Listen(path string) (net.Listener, error) {
	l := &pipeListener{path: path, first: true}
	handle, err := l.create()
	if err != nil {
		return nil, err
	}
	l.pending = handle
	return l, nil
}

// Dial opens the running app's named pipe.
func Dial(path string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), appTimeout)
	defer cancel()
	return dialContext(ctx, path)
}

func dialContext(ctx context.Context, path string) (net.Conn, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	for {
		handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return pipeConn(handle, path)
		}
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) {
			return nil, err
		}
		// A previous client connected before Accept created the next instance.
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// Named pipes are file handles, not Winsock sockets. Overlapped I/O
// lets os.File enforce the same deadlines as the Unix transport.
type pipeConnection struct {
	*os.File
	address pipeAddress
}

func (c pipeConnection) LocalAddr() net.Addr  { return c.address }
func (c pipeConnection) RemoteAddr() net.Addr { return c.address }
func pipeConn(h windows.Handle, path string) (net.Conn, error) {
	file := os.NewFile(uintptr(h), path)
	if file == nil {
		windows.CloseHandle(h)
		return nil, errors.New("UNREACHABLE")
	}
	return pipeConnection{file, pipeAddress(path)}, nil
}

type pipeListener struct {
	acceptMu   sync.Mutex
	mu         sync.Mutex
	connecting bool
	path       string
	pending    windows.Handle
	first      bool
	closed     bool
}

func (l *pipeListener) create() (windows.Handle, error) {
	sa, free, err := userSecurity()
	if err != nil {
		return 0, err
	}
	defer free()
	name, err := windows.UTF16PtrFromString(l.path)
	if err != nil {
		return 0, err
	}
	flags := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED)
	if l.first {
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	handle, err := windows.CreateNamedPipe(name, flags, windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_REJECT_REMOTE_CLIENTS, windows.PIPE_UNLIMITED_INSTANCES, 64*1024, 64*1024, 0, sa)
	if err != nil {
		return 0, err
	}
	l.first = false
	return handle, nil
}

func (l *pipeListener) Accept() (net.Conn, error) {
	l.acceptMu.Lock()
	defer l.acceptMu.Unlock()
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(event)
	op := windows.Overlapped{HEvent: event}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, net.ErrClosed
	}
	if l.pending == 0 {
		l.pending, err = l.create()
		if err != nil {
			l.mu.Unlock()
			return nil, err
		}
	}
	handle := l.pending
	err = windows.ConnectNamedPipe(handle, &op)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		l.connecting = true
		l.mu.Unlock()
		var n uint32
		err = windows.GetOverlappedResult(handle, &op, &n, true)
		l.mu.Lock()
		l.connecting = false
	}
	l.pending = 0
	closed := l.closed
	l.mu.Unlock()
	if closed {
		windows.CloseHandle(handle)
		return nil, net.ErrClosed
	}
	if err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		windows.CloseHandle(handle)
		return nil, err
	}
	return pipeConn(handle, l.path)
}

func (l *pipeListener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if l.connecting {
		// Accept owns the handle until the pending operation completes.
		if err := windows.CancelIoEx(l.pending, nil); err != nil && !errors.Is(err, windows.ERROR_NOT_FOUND) {
			return err
		}
	} else if l.pending != 0 {
		err := windows.CloseHandle(l.pending)
		l.pending = 0
		return err
	}
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddress(l.path) }

type pipeAddress string

func (a pipeAddress) Network() string { return "pipe" }
func (a pipeAddress) String() string  { return string(a) }

func currentSID() (string, error) {
	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String(), nil
}

func userSecurity() (*windows.SecurityAttributes, func(), error) {
	sid, err := currentSID()
	if err != nil {
		return nil, nil, err
	}
	// Only the current user may open the pipe: a protected DACL granting
	// GENERIC_ALL to that user's SID and nobody else.
	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + sid + ")")
	if err != nil {
		return nil, nil, err
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	return sa, func() {}, nil
}
