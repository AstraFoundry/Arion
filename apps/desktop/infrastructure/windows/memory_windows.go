//go:build windows

package windows

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"arion.local/core/contracts"
	"arion.local/core/domain"
	win "golang.org/x/sys/windows"
)

var procGetClipboardOwner = user32.NewProc("GetClipboardOwner")

func windowPID(window uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(window, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func memoryApp(window uintptr) (id, name string) {
	pid := windowPID(window)
	if pid == 0 || int(pid) == os.Getpid() {
		return "", ""
	}
	handle, err := win.OpenProcess(win.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", ""
	}
	defer win.CloseHandle(handle)
	var buffer [1024]uint16
	size := uint32(len(buffer))
	if err := win.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", ""
	}
	name = filepath.Base(win.UTF16ToString(buffer[:size]))
	return strings.ToLower(name), name
}

// ForegroundMemoryApp names the foreground process. own is this process.
// secure is a password field. It reads no field text.
func ForegroundMemoryApp() (id, name string, own, secure bool) {
	window, _, _ := procGetForegroundWindow.Call()
	if window == 0 {
		return "", "", false, false
	}
	if int(windowPID(window)) == os.Getpid() {
		return "", "", true, false
	}
	id, name = memoryApp(window)
	_, secure, _ = dictationInput(windowPID(window))
	return id, name, false, secure
}

// MemorySelectionTarget identifies the foreground selection's app.
func (t *Targets) MemorySelectionTarget() (app, name string, own bool) {
	window, _, _ := procGetForegroundWindow.Call()
	if int(windowPID(window)) == os.Getpid() {
		return "", "", true
	}
	app, name = memoryApp(window)
	return app, name, false
}

// MemoryClipboardTarget describes clipboard text only while the owner and
// foreground are the same external process. It reads no field text.
func (t *Targets) MemoryClipboardTarget(revision uint64) (contracts.TargetSnapshot, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := historyInit.Call(0, 0)
	if historyOK(hr) {
		defer historyUninit.Call()
	} else if uint32(hr) != 0x80010106 {
		return contracts.TargetSnapshot{}, domain.Fail(domain.CodeTargetUnsupported, "clipboard field unavailable")
	}
	window, _, _ := procGetForegroundWindow.Call()
	owner, _, _ := procGetClipboardOwner.Call()
	pid := windowPID(window)
	if pid == 0 || pid != windowPID(owner) || int(pid) == os.Getpid() {
		return contracts.TargetSnapshot{}, domain.Fail(domain.CodeTargetChanged, "clipboard owner unavailable")
	}
	input, known := readHistoryInput(pid)
	if !known || input == nil {
		return contracts.TargetSnapshot{}, domain.Fail(domain.CodeTargetUnsupported, "clipboard field unavailable")
	}
	defer input.close()
	id, name := memoryApp(window)
	if now, _, _ := procGetForegroundWindow.Call(); now != window || ClipboardSequence() != revision {
		return contracts.TargetSnapshot{}, domain.Fail(domain.CodeTargetChanged, "clipboard owner changed")
	}
	return contracts.TargetSnapshot{Application: id, ApplicationName: name, Sensitive: input.secure}, nil
}
