package modelendpoint

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestListenLoopbackOnly(t *testing.T) {
	ln, err := ListenLoopback()
	if err != nil {
		t.Fatal(err)
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) || addr.Port == 0 {
		t.Fatalf("listener %v", ln.Addr())
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv := Serve(ctx, ln, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), func(err error) {
		t.Errorf("serve: %v", err)
	})
	cancel()
	shutdown, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := srv.Shutdown(shutdown); err != nil {
		t.Fatal(err)
	}
}
