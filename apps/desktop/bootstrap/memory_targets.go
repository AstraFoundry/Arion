package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/powercontext"
	"arion.local/desktop/ui/shared/runtime"
)

const memoryRequestTimeout = 15 * time.Second

type memoryCredentials struct {
	ID      string                 `json:"id"`
	BaseURL string                 `json:"baseURL"`
	Key     string                 `json:"key,omitempty"`
	Remote  bool                   `json:"remote,omitempty"`
	Sources []runtime.MemorySource `json:"sources,omitempty"`
}

type memoryCredentialStore interface {
	Get(string) (string, error)
	Put(string, string) error
	Delete(string) error
}

// memoryTarget is main-thread state. The gateway resolves a separate,
// immutable connection snapshot keyed by its opaque ID.
type memoryTarget struct {
	credentials memoryCredentials
	status      runtime.MemoryTarget
	busy        bool
	delivering  bool
	checkHealth bool
	nextSources *[]runtime.MemorySource
	disconnect  bool
}

func memoryAccount(id string) string { return "memory-gateway/" + id }

func (c memoryCredentials) destination(kind string) application.MemoryDestination {
	policy := domain.MemoryTargetPolicy{Endpoint: c.BaseURL, RemoteConfirmed: c.Remote}
	for _, source := range c.Sources {
		policy.AllowedSources = append(policy.AllowedSources, domain.EvidenceSourceKind(source))
	}
	return application.MemoryDestination{Target: ports.MemoryTarget{Kind: domain.MemoryOutboundTarget(kind), ID: c.ID}, Policy: policy}
}

func (c memoryCredentials) connection() powercontext.Connection {
	return powercontext.Connection{Endpoint: c.BaseURL, Token: c.Key, RemoteConfirmed: c.Remote}
}

func (c memoryCredentials) valid() bool {
	loopback, err := domain.MemoryEndpointIsLoopback(c.BaseURL)
	if err != nil || c.ID == "" || strings.ContainsAny(c.BaseURL, "?#") || c.Remote == loopback {
		return false
	}
	for _, source := range c.Sources {
		if !slices.Contains(application.MemorySources, source) {
			return false
		}
	}
	return true
}

type memoryGateways map[domain.MemoryOutboundTarget]ports.MemoryGateway

func (g memoryGateways) Health(ctx context.Context, target ports.MemoryTarget) error {
	return g[target.Kind].Health(ctx, target)
}

func (g memoryGateways) Capabilities(ctx context.Context, target ports.MemoryTarget) (ports.MemoryGatewayCapabilities, error) {
	return g[target.Kind].Capabilities(ctx, target)
}

func (g memoryGateways) Capture(ctx context.Context, target ports.MemoryTarget, records []domain.Evidence) error {
	return g[target.Kind].Capture(ctx, target, records)
}

func (g memoryGateways) Recall(ctx context.Context, target ports.MemoryTarget, request ports.MemoryRecallRequest) ([]domain.Evidence, error) {
	return g[target.Kind].Recall(ctx, target, request)
}

func (g memoryGateways) Delete(ctx context.Context, target ports.MemoryTarget) error {
	return g[target.Kind].Delete(ctx, target)
}

func (m *memoryPortal) resolve(_ context.Context, target ports.MemoryTarget) (powercontext.Connection, error) {
	value, ok := m.connections.Load(target)
	if !ok {
		return powercontext.Connection{}, ports.MemoryCodeRejected
	}
	return value.(powercontext.Connection), nil
}

func (m *memoryPortal) saveTarget(id string, credentials memoryCredentials) error {
	data, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	if err := m.keys.Put(memoryAccount(id), string(data)); err != nil {
		return memoryFailure(runtime.MemoryCodeStore)
	}
	return nil
}

func (a *App) connectMemoryTarget(id, baseURL, key string, remote bool) {
	m := a.portal
	if m == nil || !a.state.Preferences.Memory.Enabled || a.state.Memory.Store.Deleting {
		return
	}
	target := m.targets[id]
	if target == nil || target.busy || target.credentials.ID != "" {
		return
	}
	baseURL = strings.TrimSpace(baseURL)
	loopback, err := domain.MemoryEndpointIsLoopback(baseURL)
	credentials := memoryCredentials{ID: newID(), BaseURL: baseURL, Key: key, Remote: !loopback && remote}
	target.status = runtime.MemoryTarget{ID: id, Phase: runtime.MemoryVerifying}
	validAddress := err == nil && !strings.ContainsAny(baseURL, "?#")
	if validAddress {
		target.status.BaseURL = baseURL
		target.status.Remote = credentials.Remote
	}
	var invalid error
	switch {
	case !validAddress:
		invalid = ports.MemoryCodeAddress
	case !loopback && !remote:
		invalid = ports.MemoryCodeRemote
	case m.store == nil:
		invalid = memoryFailure(runtime.MemoryCodeStoreIO)
	}
	if invalid != nil {
		target.status.Phase = runtime.MemoryDisconnected
		target.status.Failure = a.recordMemoryFailure("connect", "", id, invalid)
		a.projectMemoryTargets()
		return
	}
	a.projectMemoryTargets()
	a.runMemoryTarget(target, "connect", func(ctx context.Context) error {
		dest := credentials.destination(id)
		m.connections.Store(dest.Target, credentials.connection())
		_, failure := application.CheckMemoryDestination(ctx, m.gateways[dest.Target.Kind], dest)
		if failure == nil {
			failure = m.saveTarget(id, credentials)
		}
		if failure != nil {
			m.connections.Delete(dest.Target)
			return errors.Join(failure, m.store.DropTarget(m.ctx, dest.Target))
		}
		return nil
	}, func(err error) {
		target.status.Phase = runtime.MemoryDisconnected
		if err == nil {
			target.credentials = credentials
			target.status.Phase = runtime.MemoryConnected
			target.status.Healthy = true
		}
	})
}

func (a *App) disconnectMemoryTarget(id string) {
	m := a.portal
	target := a.connectedMemoryTarget(id)
	if target == nil {
		return
	}
	if target.busy {
		target.disconnect = true
		target.nextSources = nil
		return
	}
	dest := target.credentials.destination(id)
	var removed bool
	a.runMemoryTarget(target, "disconnect", func(ctx context.Context) error {
		if err := m.store.DropTarget(ctx, dest.Target); err != nil {
			return err
		}
		if err := m.keys.Delete(memoryAccount(id)); err != nil {
			return memoryFailure(runtime.MemoryCodeStore)
		}
		removed = true
		m.connections.Delete(dest.Target)
		return nil
	}, func(err error) {
		if removed {
			target.credentials = memoryCredentials{}
			target.status = runtime.MemoryTarget{ID: id, Phase: runtime.MemoryDisconnected}
		}
	})
}

func (a *App) connectedMemoryTarget(id string) *memoryTarget {
	if a.portal == nil || a.portal.store == nil || a.state.Memory.Store.Deleting {
		return nil
	}
	target := a.portal.targets[id]
	if target == nil || target.credentials.ID == "" {
		return nil
	}
	return target
}

func (a *App) setMemoryTargetSources(id string, sources []runtime.MemorySource) {
	target := a.connectedMemoryTarget(id)
	if target == nil || target.disconnect {
		return
	}
	credentials := target.credentials
	credentials.Sources = nil
	for _, source := range application.MemorySources {
		if slices.Contains(sources, source) {
			credentials.Sources = append(credentials.Sources, source)
		}
	}
	target.status.Sources = credentials.Sources
	a.projectMemoryTargets()
	if target.busy {
		target.nextSources = &credentials.Sources
		return
	}
	a.runMemoryTarget(target, "sources", func(context.Context) error {
		return a.portal.saveTarget(id, credentials)
	}, func(err error) {
		if err == nil {
			target.credentials = credentials
		}
		if target.nextSources == nil {
			target.status.Sources = target.credentials.Sources
		}
	})
}

func (a *App) retryMemoryTarget(id string) {
	target := a.connectedMemoryTarget(id)
	if target == nil || target.busy || !a.state.Preferences.Memory.Enabled {
		return
	}
	m := a.portal
	dest := target.credentials.destination(id)
	target.checkHealth = false
	a.runMemoryTarget(target, "retry", func(ctx context.Context) error {
		if _, err := application.CheckMemoryDestination(ctx, m.gateways[dest.Target.Kind], dest); err != nil {
			return err
		}
		return m.store.ResumeTarget(ctx, dest.Target)
	}, func(err error) {
		if !errors.Is(err, context.Canceled) {
			target.status.Healthy = err == nil
		}
	})
}

func (a *App) runMemoryTarget(target *memoryTarget, operation string, work func(context.Context) error, done func(error)) {
	m := a.portal
	target.busy = true
	id := target.status.ID
	a.resetMemoryProcessing()
	ctx, cancel := context.WithTimeout(m.ctx, memoryRequestTimeout)
	if operation == "connect" || operation == "retry" {
		m.verifications[id] = cancel
	}
	go func() {
		defer cancel()
		err := work(ctx)
		failure := a.recordMemoryFailure(operation, "", id, err)
		a.post(func() {
			delete(m.verifications, id)
			target.busy = false
			done(err)
			if !errors.Is(err, context.Canceled) || failure != "" {
				target.status.Failure = memoryTargetCode(failure)
			}
			a.projectMemoryTargets()
			a.runPendingMemoryDelete()
			if !a.state.Memory.Store.Deleting {
				switch {
				case target.disconnect:
					target.disconnect = false
					a.disconnectMemoryTarget(id)
				case target.nextSources != nil:
					sources := *target.nextSources
					target.nextSources = nil
					a.setMemoryTargetSources(id, sources)
				}
			}
			a.refreshMemoryCounts()
			a.scheduleMemoryDelivery()
		})
	}()
}

func (a *App) projectMemoryTargets() {
	m := a.portal
	var targets []runtime.MemoryTarget
	for _, id := range runtime.MemoryTargets {
		targets = append(targets, m.targets[id].status)
	}
	a.state.Memory.Targets = targets
	a.noteMCP()
}
