package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/agentsessions"
	"arion.local/desktop/infrastructure/diagnostics"
	"arion.local/desktop/infrastructure/evidencestore"
	"arion.local/desktop/infrastructure/keystore"
	"arion.local/desktop/infrastructure/memorygateway/nowledge"
	"arion.local/desktop/infrastructure/memorygateway/powercontext"
	"arion.local/desktop/internal/account"
	"arion.local/desktop/ui/shared/runtime"
	"github.com/egoist/mygo"
)

type memoryStore interface {
	ports.EvidenceStore
	ports.SuggestionStore
	SourceCounts(context.Context) (map[domain.EvidenceSourceKind]int, error)
	DeliveryCounts(context.Context, ports.MemoryTarget, []domain.EvidenceSourceKind) (int, int, error)
	ResumeTarget(context.Context, ports.MemoryTarget) error
	Close() error
}

// memoryPortal holds state owned by the main thread. Jobs get snapshots
// and cancel when their permission or target changes.
type memoryPortal struct {
	ctx             context.Context
	stop            context.CancelFunc
	processing      context.Context
	stopProcessing  context.CancelFunc
	capturing       context.Context
	stopCapture     context.CancelFunc
	sourceWork      map[runtime.MemorySource]memorySourceWork
	store           memoryStore
	keys            memoryCredentialStore
	capture         *application.CaptureService
	delivery        map[domain.MemoryOutboundTarget]*application.DeliveryService
	suggestions     *application.SuggestionService
	inference       *application.PortalInferenceRouter
	gateways        memoryGateways
	targets         map[string]*memoryTarget
	verifications   map[string]context.CancelFunc
	connections     sync.Map
	tailer          *agentsessions.Tailer
	agentStore      *evidencestore.Store
	agents          map[application.AgentClient]*memoryAgent
	opening         bool
	delivering      bool
	deletePending   bool
	deleteRemote    bool
	maintaining     bool
	suggesting      bool
	suggestAgain    bool
	counting        bool
	countAgain      bool
	lastPurge       time.Time
	lastSuggestions time.Time
	scope           ports.MemoryScope
	captureEpoch    atomic.Uint64
	clipboardEpoch  uint64
	scenes          *application.SceneTermCache
	screen          application.ScreenGrabber
	screenEpoch     uint64
	screenShortcut  string
	focus           ports.MemoryScope
	focusKnown      bool
	focusSet        bool
	focusWatch      bool
	endpointStop    context.CancelFunc
	endpointServer  *http.Server
	endpointGen     uint64
	endpointOpening bool
	endpointKey     string
	endpointToken   atomic.Value
	mcpStop         context.CancelFunc
	mcpGen          uint64
	mcpOpening      bool
	mcpMu           sync.Mutex
	mcpOn           bool
	mcpStore        ports.EvidenceStore
	mcpGateway      ports.MemoryGateway
	mcpTargets      []application.MemoryDestination
}

type memorySourceWork struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type memoryClock struct{}

func (memoryClock) Now() time.Time { return time.Now() }

func (a *App) startMemory() {
	m := a.portal
	m.ctx, m.stop = context.WithCancel(context.Background())
	m.keys = keystore.Catalog{Service: desktopProfile(mygo.IsDev())}
	m.targets = make(map[string]*memoryTarget)
	m.verifications = make(map[string]context.CancelFunc)
	m.agents = make(map[application.AgentClient]*memoryAgent)
	for _, id := range runtime.MemoryTargets {
		m.targets[id] = &memoryTarget{status: runtime.MemoryTarget{ID: id, Phase: runtime.MemoryDisconnected}}
	}
	for _, client := range application.AgentClients {
		m.agents[client] = &memoryAgent{status: runtime.MemoryAgentStatus{Client: client}, restore: true}
	}
	a.resetMemoryProcessing()
	a.resetMemoryCapture()
	a.configureMemoryAgents(application.MemoryPreferences{}, a.state.Preferences.Memory, true)
	a.projectMemoryTargets()
	a.openMemory()
	a.registerMemoryCaptureShortcut()
	if !a.screenGrabber().Supported() {
		a.projectScreenUnsupported()
	}
	a.syncMemoryEndpoint()
	a.syncMemoryMCP()
	a.watchMemoryFocus()
	mygo.App.OnQuit(func() {
		m.stop()
		if m.store != nil {
			a.recordMemoryFailure("store", "", "", m.store.Close())
		}
	})
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-m.ctx.Done():
				return
			case <-ticker.C:
				scope, known := a.memoryFocus()
				a.post(func() {
					a.pollMemory()
					a.noteMemoryFocus(scope, known)
				})
			}
		}
	}()
}

func (a *App) openMemory() {
	m := a.portal
	if m.opening || m.store != nil {
		return
	}
	m.opening = true
	enabled := a.state.Preferences.Memory.Enabled
	path := filepath.Join(a.opts.DataDir, "memory.db")
	service := desktopProfile(mygo.IsDev())
	go func() {
		var store *evidencestore.Store
		var err error
		_, statErr := os.Lstat(path)
		if enabled || !errors.Is(statErr, os.ErrNotExist) {
			store, err = evidencestore.Open(m.ctx, path, func(ctx context.Context, existing bool) ([]byte, error) {
				return keystore.EvidenceKey(ctx, service, existing)
			})
		}
		failure := a.recordMemoryFailure("store", "", "", err)
		var restored map[string]memoryTarget
		var home string
		var homeErr error
		if store != nil {
			context.AfterFunc(m.ctx, func() {
				a.recordMemoryFailure("store", "", "", store.Close())
			})
			restored = a.restoreMemoryTargets()
			home, homeErr = os.UserHomeDir()
			if homeErr != nil {
				a.recordMemoryFailure("agents", runtime.MemorySourceAgents, "", agentsessions.Unreadable)
			}
		}
		a.post(func() {
			m.opening = false
			a.state.Memory.Store.Failure = failure
			if store == nil {
				if err == nil && !enabled && a.state.Preferences.Memory.Enabled {
					a.openMemory()
				}
				return
			}
			m.store, m.agentStore = store, store
			m.tailer = agentsessions.New(home, store, agentsessions.Versions{
				ClaudeCode: []string{"2.1.207"}, Codex: []string{"0.200.0"},
			})
			client := &http.Client{Timeout: memoryRequestTimeout}
			m.gateways = memoryGateways{
				domain.MemoryTargetPowerContext: powercontext.New(client, m.resolve, store, "Arion"),
				domain.MemoryTargetNowledge:     nowledge.New(client, m.resolve, store, ""),
			}
			m.capture = application.NewCaptureService(store, memoryClock{})
			a.snapshot.Lock()
			m.scenes = application.NewSceneTermCache(store, m.gateways, memoryClock{})
			a.snapshot.Unlock()
			m.delivery = make(map[domain.MemoryOutboundTarget]*application.DeliveryService)
			for kind, gateway := range m.gateways {
				m.delivery[kind] = application.NewDeliveryService(store, gateway, memoryClock{})
			}
			m.suggestions = application.NewSuggestionService(store, store, m.gateways, m.inference, actions{a}.addMemoryHotword)
			for id, target := range restored {
				*m.targets[id] = target
			}
			a.projectMemoryTargets()
			a.refreshMemoryCounts()
			a.pollMemory()
		})
	}()
}

func (a *App) restoreMemoryTargets() map[string]memoryTarget {
	m := a.portal
	targets := make(map[string]memoryTarget)
	for _, id := range runtime.MemoryTargets {
		raw, err := m.keys.Get(memoryAccount(id))
		if errors.Is(err, account.ErrNotFound) {
			continue
		}
		t := memoryTarget{status: runtime.MemoryTarget{ID: id, Phase: runtime.MemoryDisconnected}}
		if err != nil || json.Unmarshal([]byte(raw), &t.credentials) != nil || !t.credentials.valid() {
			t.credentials = memoryCredentials{}
			t.status.Failure = a.recordMemoryFailure("store", "", id, memoryFailure(runtime.MemoryCodeStore))
		} else {
			c := t.credentials
			m.connections.Store(c.destination(id).Target, c.connection())
			t.status = runtime.MemoryTarget{ID: id, Phase: runtime.MemoryConnected, BaseURL: c.BaseURL, Remote: c.Remote, Sources: c.Sources}
			t.checkHealth = true
		}
		targets[id] = t
	}
	return targets
}

func (a *App) configureMemory(before application.Preferences) {
	m := a.portal
	next := a.state.Preferences
	if m == nil || m.ctx == nil || (before.Clipboard.Enabled == next.Clipboard.Enabled && reflect.DeepEqual(before.Memory, next.Memory)) {
		return
	}
	if !next.Memory.Enabled {
		for _, cancel := range m.verifications {
			cancel()
		}
		a.state.Memory.Suggestions = nil
	}
	if before.Memory.Enabled != next.Memory.Enabled || !slices.Equal(before.Memory.ExcludedApps, next.Memory.ExcludedApps) {
		a.resetMemoryCapture()
	} else {
		for _, source := range application.MemorySources {
			if before.Memory.SourceOn(source) != next.Memory.SourceOn(source) ||
				(source == runtime.MemorySourceClipboard && before.Clipboard.Enabled != next.Clipboard.Enabled) {
				a.resetMemorySource(source)
			}
		}
	}
	a.resetMemoryProcessing()
	a.configureMemoryAgents(before.Memory, next.Memory, false)
	a.registerMemoryCaptureShortcut()
	if before.Memory.Retention() != next.Memory.Retention() || before.Memory.Enabled != next.Memory.Enabled {
		m.lastPurge = time.Time{}
	}
	m.lastSuggestions = time.Time{}
	if next.Memory.Enabled && m.store == nil {
		a.openMemory()
	}
	a.syncMemoryEndpoint()
	a.syncMemoryMCP()
	a.pollMemory()
}

func (a *App) resetMemoryProcessing() {
	m := a.portal
	if m.stopProcessing != nil {
		m.stopProcessing()
	}
	m.processing, m.stopProcessing = context.WithCancel(m.ctx)
}

func (a *App) resetMemoryCapture() {
	m := a.portal
	if m.stopCapture != nil {
		m.stopCapture()
	}
	m.capturing, m.stopCapture = context.WithCancel(m.ctx)
	m.sourceWork = make(map[runtime.MemorySource]memorySourceWork)
	for _, source := range application.MemorySources {
		a.resetMemorySource(source)
	}
}

func (a *App) resetMemorySource(source runtime.MemorySource) {
	m := a.portal
	if work := m.sourceWork[source]; work.cancel != nil {
		work.cancel()
	}
	ctx, cancel := context.WithCancel(m.capturing)
	m.sourceWork[source] = memorySourceWork{ctx: ctx, cancel: cancel}
	switch source {
	case runtime.MemorySourceDictation:
		m.captureEpoch.Add(1)
	case runtime.MemorySourceClipboard:
		m.clipboardEpoch++
	}
}

type memoryFailure string

func (code memoryFailure) Error() string { return string(code) }

func (a *App) recordMemoryFailure(op string, source runtime.MemorySource, target string, err error) string {
	if err == nil {
		return ""
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var first string
		for _, cause := range joined.Unwrap() {
			if code := a.recordMemoryFailure(op, source, target, cause); first == "" {
				first = code
			}
		}
		return first
	}
	var gateway ports.MemoryFailureCode
	var store evidencestore.Code
	var agent agentsessions.Code
	var failure memoryFailure
	code := "IO_FAILED"
	switch {
	case errors.As(err, &gateway):
		code = string(gateway)
	case errors.As(err, &store):
		code = string(store)
	case errors.As(err, &agent):
		code = string(agent)
	case errors.As(err, &failure):
		code = string(failure)
	case errors.Is(err, context.Canceled):
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		code = "TIMEOUT"
	case domain.CodeOf(err) == domain.CodePermissionDenied:
		code = runtime.MemoryCodePermission
	case domain.CodeOf(err) == domain.CodeSecureFieldBlocked:
		code = runtime.MemoryCodeSecureInput
	case domain.CodeOf(err) == domain.CodeTargetChanged, domain.CodeOf(err) == domain.CodeTargetUnsupported:
		code = runtime.MemoryCodeUnreadable
	}
	a.recordEntry(diagnostics.Entry{Event: "memory_failed", Memory: &diagnostics.MemoryDiagnostic{
		Operation: op, Source: string(source), Target: target, Failure: code,
	}})
	return code
}
