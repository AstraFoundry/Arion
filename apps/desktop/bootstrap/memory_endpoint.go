package bootstrap

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"arion.local/desktop/infrastructure/diagnostics"
	"arion.local/desktop/infrastructure/keystore"
	"arion.local/desktop/infrastructure/modelendpoint"
	"arion.local/desktop/infrastructure/rewriting"
	"arion.local/desktop/internal/account"
	"arion.local/desktop/ui/shared/runtime"
)

func (a *App) syncMemoryEndpoint() {
	m := a.portal
	if m == nil || m.ctx == nil {
		return
	}
	if !a.state.Preferences.Memory.Endpoint {
		if m.endpointStop != nil || m.endpointOpening || a.state.Memory.Endpoint != (runtime.MemoryEndpoint{}) {
			a.stopMemoryEndpoint()
		}
		return
	}
	if m.endpointStop != nil || m.endpointOpening {
		return
	}
	m.endpointOpening = true
	go a.openMemoryEndpoint(m.endpointGen)
}

func (a *App) stopMemoryEndpoint() {
	m := a.portal
	m.endpointGen++
	m.endpointOpening = false
	if m.endpointStop != nil {
		m.endpointStop()
		m.endpointStop = nil
	}
	m.endpointServer = nil
	m.endpointKey = ""
	m.endpointToken.Store("")
	a.state.Memory.Endpoint = runtime.MemoryEndpoint{}
}

func shutdownEndpoint(srv *http.Server, record func(string, time.Duration)) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := srv.Shutdown(ctx)
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, http.ErrServerClosed) {
		record(runtime.MemoryCodePort, 0)
	}
	if err := srv.Close(); err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, http.ErrServerClosed) {
		record(runtime.MemoryCodePort, 0)
	}
}

func (a *App) openMemoryEndpoint(gen uint64) {
	key, code := a.loadEndpointKey()
	var ln net.Listener
	if code == "" {
		var err error
		ln, err = modelendpoint.ListenLoopback()
		if err != nil {
			code = runtime.MemoryCodePort
		}
	}
	a.post(func() {
		m := a.portal
		if gen != m.endpointGen || !a.state.Preferences.Memory.Endpoint || m.ctx.Err() != nil {
			a.closeEndpointListener(ln)
			m.endpointOpening = false
			return
		}
		m.endpointOpening = false
		if code != "" {
			a.closeEndpointListener(ln)
			a.failMemoryEndpoint(code)
			return
		}
		m.endpointKey = key
		m.endpointToken.Store(key)
		ctx, cancel := context.WithCancel(m.ctx)
		handler := modelendpoint.Handler{
			Key: func() string {
				value, _ := m.endpointToken.Load().(string)
				return value
			},
			Complete: m.inference.CompleteEndpoint,
			ModelID:  rewriting.DefaultModel,
			Observe:  a.recordEndpoint,
		}
		srv := modelendpoint.Serve(ctx, ln, handler, func(error) {
			a.post(func() {
				if gen == m.endpointGen && a.state.Preferences.Memory.Endpoint {
					a.failMemoryEndpoint(runtime.MemoryCodePort)
				}
			})
		})
		m.endpointStop = cancel
		m.endpointServer = srv
		go func() {
			<-ctx.Done()
			shutdownEndpoint(srv, a.recordEndpoint)
		}()
		a.state.Memory.Endpoint = runtime.MemoryEndpoint{Running: true, URL: "http://" + ln.Addr().String() + "/v1", KeyHint: modelendpoint.Hint(key)}
	})
}

func (a *App) closeEndpointListener(ln net.Listener) {
	if ln == nil {
		return
	}
	if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		a.recordEndpoint(runtime.MemoryCodePort, 0)
	}
}

func (a *App) loadEndpointKey() (string, string) {
	keys := a.portal.keys
	if keys == nil {
		return "", runtime.MemoryCodeStore
	}
	raw, err := keys.Get(keystore.EndpointKeyAccount)
	switch {
	case errors.Is(err, account.ErrNotFound):
		return mintEndpointKey(keys)
	case err != nil:
		return "", runtime.MemoryCodeStore
	case !modelendpoint.ValidKey(raw):
		if err := keys.Delete(keystore.EndpointKeyAccount); err != nil {
			return "", runtime.MemoryCodeStore
		}
		return "", runtime.MemoryCodeStoreKey
	default:
		return raw, ""
	}
}

func mintEndpointKey(keys memoryCredentialStore) (string, string) {
	key, err := modelendpoint.NewKey()
	if err != nil {
		return "", runtime.MemoryCodeStoreKey
	}
	if err := keys.Put(keystore.EndpointKeyAccount, key); err != nil {
		return "", runtime.MemoryCodeStore
	}
	return key, ""
}

func (a *App) failMemoryEndpoint(code string) {
	a.stopMemoryEndpoint()
	a.state.Memory.Endpoint.Failure = code
	a.recordEndpoint(code, 0)
}

func (a *App) recordEndpoint(code string, elapsed time.Duration) {
	outcome := "ok"
	switch code {
	case "":
	case "CANCELLED":
		outcome = "cancelled"
	case "TIMEOUT":
		outcome = "timeout"
	default:
		outcome = "failed"
	}
	a.recordEntry(diagnostics.Entry{Event: "memory_endpoint", Outcome: outcome, DurationMs: float64(elapsed) / float64(time.Millisecond), Memory: &diagnostics.MemoryDiagnostic{Operation: "endpoint", Source: "endpoint", Failure: code}})
}

func (x actions) RegenerateMemoryEndpointKey() {
	a := x.a
	if a.portal == nil || a.portal.keys == nil || !a.state.Preferences.Memory.Endpoint {
		if a.portal != nil {
			a.state.Memory.Endpoint.Failure = runtime.MemoryCodeOff
		}
		return
	}
	go func() {
		key, code := mintEndpointKey(a.portal.keys)
		a.post(func() {
			if !a.state.Preferences.Memory.Endpoint {
				return
			}
			if code != "" {
				a.failMemoryEndpoint(code)
				return
			}
			a.portal.endpointKey = key
			a.portal.endpointToken.Store(key)
			a.state.Memory.Endpoint.KeyHint = modelendpoint.Hint(key)
			a.state.Memory.Endpoint.Failure = ""
			if a.portal.endpointStop == nil {
				// Drop an open that already read the previous key.
				a.portal.endpointGen++
				a.portal.endpointOpening = false
				a.syncMemoryEndpoint()
			}
		})
	}()
}

func (x actions) CopyMemoryEndpointKey() bool {
	if x.a.portal == nil || !modelendpoint.ValidKey(x.a.portal.endpointKey) {
		return false
	}
	return x.a.copyTranscript(x.a.portal.endpointKey)
}
