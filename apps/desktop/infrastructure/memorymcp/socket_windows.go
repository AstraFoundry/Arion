//go:build windows

package memorymcp

import (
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
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(handle), path)
	if file == nil {
		windows.CloseHandle(handle)
		return nil, errors.New("UNREACHABLE")
	}
	conn, err := net.FileConn(file)
	file.Close()
	if err != nil {
		return nil, err
	}
	return conn, nil
}

type pipeListener struct {
	mu      sync.Mutex
	path    string
	pending windows.Handle
	first   bool
	closed  bool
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
	flags := uint32(windows.PIPE_ACCESS_DUPLEX)
	if l.first {
		flags |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	handle, err := windows.CreateNamedPipe(name, flags, windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_NOWAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, windows.PIPE_UNLIMITED_INSTANCES, 64*1024, 64*1024, 0, sa)
	if err != nil {
		return 0, err
	}
	l.first = false
	return handle, nil
}

func (l *pipeListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, net.ErrClosed
	}
	handle := l.pending
	l.pending = 0
	l.mu.Unlock()
	if handle == 0 {
		var err error
		handle, err = l.create()
		if err != nil {
			return nil, err
		}
	}
	for {
		l.mu.Lock()
		closed := l.closed
		l.mu.Unlock()
		if closed {
			windows.CloseHandle(handle)
			return nil, net.ErrClosed
		}
		err := windows.ConnectNamedPipe(handle, nil)
		if errors.Is(err, windows.ERROR_PIPE_LISTENING) {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
			windows.CloseHandle(handle)
			return nil, err
		}
		break
	}
	file := os.NewFile(uintptr(handle), l.path)
	if file == nil {
		windows.CloseHandle(handle)
		return nil, errors.New("UNREACHABLE")
	}
	conn, err := net.FileConn(file)
	file.Close()
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func (l *pipeListener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	if l.pending != 0 {
		windows.CloseHandle(l.pending)
		l.pending = 0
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
