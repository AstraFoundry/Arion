package modelendpoint

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"
)

// ListenLoopback binds 127.0.0.1 on a free port and refuses any other address.
func ListenLoopback() (net.Listener, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || addr.IP == nil || !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		ln.Close()
		return nil, errors.New("PORT")
	}
	return ln, nil
}

// Serve accepts on ln until ctx is cancelled. Shutdown closes the listener
// and the base context cancels in-flight requests. fail receives an
// unexpected serve error, not the normal close.
func Serve(ctx context.Context, ln net.Listener, handler http.Handler, fail func(error)) *http.Server {
	srv := &http.Server{
		Handler:           handler,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) && fail != nil {
			fail(err)
		}
	}()
	return srv
}
