//go:build arion_e2e && (darwin || windows)

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/bootstrap"
	"arion.local/desktop/infrastructure/memorygateway/nowledge"
	"arion.local/desktop/infrastructure/memorygateway/powercontext"
	"arion.local/desktop/infrastructure/memorymcp"
	"arion.local/desktop/ui/pages/settings"
	arion "arion.local/desktop/ui/shared/runtime"
	"github.com/egoist/mygo"
)

type nativeBindings struct{ nowledge.BindingStore }

func (nativeBindings) LoadScope(context.Context, ports.MemoryTarget) (string, error) {
	return "native", nil
}
func (nativeBindings) SaveScope(context.Context, ports.MemoryTarget, string) error { return nil }
func (nativeBindings) BeginSource(context.Context, ports.MemoryTarget, string) (string, bool, bool, error) {
	return "", false, false, nil
}
func (nativeBindings) SaveSource(context.Context, ports.MemoryTarget, string, string, bool) error {
	return nil
}

// Exercise both HTTP adapters with independent synthetic writes. The delayed
// endpoint must supply its own content across the real per-user transport.
func TestNativeMemoryRoundTrip(t *testing.T) {
	var fast, slow atomic.Value
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/source-limits":
			fmt.Fprint(w, `{"source_content_max_chars":256,"source_content_max_chars_ceiling":256}`)
		case "/v1/sources/content/batch":
			var batch struct{ Sources []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&batch) != nil || len(batch.Sources) != 1 {
				w.WriteHeader(400)
				return
			}
			fast.Store(batch.Sources[0].Content)
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"status":"accepted","sources":[{"source":{"source_id":"native"},"position":1}]}`)
		case "/sources/ingest/content":
			var item struct{ Name, Content string }
			if json.NewDecoder(r.Body).Decode(&item) != nil {
				w.WriteHeader(400)
				return
			}
			slow.Store(item.Content)
			fmt.Fprintf(w, `{"source_id":"native","original_name":%q,"lifecycle_state":"extracted"}`, item.Name)
		case "/v1/context/prepare":
			fmt.Fprintf(w, `{"schema":"powercontext.prepared-context.v1","status":"ready","content":%q}`, fast.Load())
		case "/memories/search":
			close(started)
			select {
			case <-r.Context().Done():
				return
			case <-time.After(900 * time.Millisecond):
				fmt.Fprintf(w, `[{"memory":{"id":"native","content":%q}}]`, slow.Load())
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	resolve := func(context.Context, ports.MemoryTarget) (powercontext.Connection, error) {
		return powercontext.Connection{Endpoint: server.URL}, nil
	}
	gates := map[domain.MemoryOutboundTarget]ports.MemoryGateway{
		domain.MemoryTargetPowerContext: powercontext.New(server.Client(), resolve, nativeBindings{}, "native"),
		domain.MemoryTargetNowledge:     nowledge.New(server.Client(), resolve, nativeBindings{}, "native"),
	}
	var targets []application.MemoryDestination
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for kind, g := range gates {
		target := ports.MemoryTarget{Kind: kind, ID: string(kind)}
		targets = append(targets, application.MemoryDestination{Target: target})
		item := domain.Evidence{SourceKind: domain.EvidenceDictation, SourceID: "native", Text: "Written by " + string(kind), CapturedAt: time.Now()}
		if err := g.Capture(ctx, target, []domain.Evidence{item}); err != nil {
			t.Fatalf("%s capture: %v", kind, err)
		}
	}
	dir := profileDir
	if runtime.GOOS == "darwin" {
		short, err := os.MkdirTemp("/tmp", "amcp")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(short)
		dir = short
	}
	path, err := memorymcp.SocketPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := memorymcp.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- memorymcp.Serve(ctx, ln, bootstrap.MemoryCallerForTest(gates, targets)) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	app.OpenSettings()
	var window *mygo.Window
	eventually(t, "settings opened", func() bool { window = app.Windows()["settings"]; return window != nil && window.IsVisible() })
	defer func() {
		window.Close()
		eventually(t, "settings released", func() bool { return app.Windows()["settings"] == nil })
	}()
	reply := make(chan string, 1)
	go func() {
		v, err := memorymcp.SocketCaller(path).Call(ctx, memorymcp.Call{Name: "recall", Query: "native"})
		reply <- fmt.Sprint(v, err)
	}()
	select {
	case <-started:
	case err := <-reply:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	app.Update(func(s *arion.State) { s.Focus = arion.SettingsFocus{Section: settings.Memory, Seq: s.Focus.Seq + 1} })
	if !nonblank(capture(t, window, "memory-round-trip", 640, 440)) {
		t.Fatal("memory settings blank")
	}
	result := <-reply
	for kind := range gates {
		if !strings.Contains(result, "Written by "+string(kind)) {
			t.Fatalf("missing %s: %s", kind, result)
		}
	}
}
