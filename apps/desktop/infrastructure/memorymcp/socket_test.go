package memorymcp

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSocketPermissionAndRead(t *testing.T) {
	// macOS rejects a Unix socket path longer than the sockaddr limit.
	// The app data directory fits; the default test temp path does not.
	dir, err := os.MkdirTemp("/tmp", "amcp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path, err := SocketPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if ln.Addr().Network() == "tcp" || strings.HasPrefix(ln.Addr().String(), "127.0.0.1") {
		t.Fatalf("socket opened a TCP listener: %s %s", ln.Addr().Network(), ln.Addr())
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %o", info.Mode().Perm())
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fake := &fakeCaller{text: "kept"}
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, ln, fake) }()
	callCtx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	result, err := SocketCaller(path).Call(callCtx, Call{Name: "search_evidence", Query: "term", AppID: "editor"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(result)
	if err != nil || !strings.Contains(string(raw), "kept") || len(fake.calls) != 1 || fake.calls[0].AppID != "editor" {
		t.Fatalf("read %s calls %#v err %v", raw, fake.calls, err)
	}
	if _, err := SocketCaller(path).Call(callCtx, Call{Name: "delete_evidence", Query: "term"}); err == nil || err.Error() != "NOT_FOUND" || len(fake.calls) != 1 {
		t.Fatalf("write call err %v calls %d", err, len(fake.calls))
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("socket serve did not stop")
	}
}
