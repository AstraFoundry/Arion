package bootstrap

import (
	"context"
	"errors"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/ui/shared/runtime"
)

func (a *App) pollMemory() {
	m := a.portal
	if m.store == nil || a.state.Memory.Store.Deleting {
		return
	}
	a.scheduleMemoryAgents()
	if a.state.Preferences.Memory.Enabled && time.Since(m.lastPurge) >= time.Hour {
		if m.maintaining {
			return
		}
		m.maintaining = true
		prefs, ctx := a.state.Preferences.Memory, m.processing
		go func() {
			err := m.capture.PurgeExpired(ctx, prefs)
			code := a.recordMemoryFailure("store", "", "", err)
			a.post(func() {
				m.maintaining = false
				if err == nil && ctx.Err() == nil && prefs.Retention() == a.state.Preferences.Memory.Retention() {
					m.lastPurge = time.Now()
					a.scheduleMemoryDelivery()
					a.scheduleMemorySuggestions()
				}
				if code != "" {
					a.state.Memory.Store.Failure = memoryStoreCode(code)
				}
				a.refreshMemoryCounts()
			})
		}()
	}
	a.scheduleMemoryDelivery()
	if time.Since(m.lastSuggestions) >= time.Minute && !m.suggesting {
		a.scheduleMemorySuggestions()
	}
}

func (a *App) memoryDestinations() []application.MemoryDestination {
	var results []application.MemoryDestination
	for _, id := range runtime.MemoryTargets {
		t := a.portal.targets[id]
		if t.credentials.ID != "" && !t.busy {
			results = append(results, t.credentials.destination(id))
		}
	}
	return results
}

func (a *App) scheduleMemoryDelivery() {
	m := a.portal
	prefs := a.state.Preferences.Memory
	if m.store == nil || m.delivering || m.maintaining || !prefs.Enabled || a.state.Memory.Store.Deleting {
		return
	}
	destinations := a.memoryDestinations()
	if len(destinations) == 0 {
		return
	}
	m.delivering = true
	ctx := m.processing
	checkHealth := make(map[ports.MemoryTarget]bool)
	for _, dest := range destinations {
		checkHealth[dest.Target] = m.targets[string(dest.Target.Kind)].checkHealth
	}
	go func() {
		defer a.post(func() {
			m.delivering = false
			a.refreshMemoryCounts()
			if ctx.Err() != nil && m.ctx.Err() == nil {
				a.scheduleMemoryDelivery()
			}
		})
		for _, dest := range destinations {
			if ctx.Err() != nil {
				return
			}
			id := string(dest.Target.Kind)
			checked := checkHealth[dest.Target]
			var err error
			if checked {
				_, err = application.CheckMemoryDestination(ctx, m.gateways, dest)
			}
			var count int
			if err == nil {
				count, err = m.delivery[dest.Target.Kind].Deliver(ctx, prefs, dest)
			}
			code := a.recordMemoryFailure("deliver", "", id, err)
			a.post(func() {
				target := m.targets[id]
				if ctx.Err() != nil || target.credentials.ID != dest.Target.ID || target.busy {
					return
				}
				target.checkHealth = false
				if checked || err != nil || count > 0 {
					target.status.Failure = memoryTargetCode(code)
					target.status.Healthy = err == nil
					a.projectMemoryTargets()
				}
			})
		}
	}()
}

func (a *App) refreshMemoryCounts() {
	m := a.portal
	if m.store == nil || a.state.Memory.Store.Deleting {
		return
	}
	if m.counting {
		m.countAgain = true
		return
	}
	m.counting = true
	destinations := a.memoryDestinations()
	ctx := m.processing
	type deliveryCount struct{ pending, delivered int }
	go func() {
		counts, err := m.store.SourceCounts(ctx)
		code := a.recordMemoryFailure("store", "", "", err)
		delivery := make(map[ports.MemoryTarget]deliveryCount)
		for _, dest := range destinations {
			pending, delivered, err := m.store.DeliveryCounts(ctx, dest.Target, dest.Policy.AllowedSources)
			a.recordMemoryFailure("store", "", string(dest.Target.Kind), err)
			if err == nil {
				delivery[dest.Target] = deliveryCount{pending, delivered}
			}
		}
		a.post(func() {
			m.counting = false
			if ctx.Err() == nil && !a.state.Memory.Store.Deleting {
				if code != "" {
					a.state.Memory.Store.Failure = memoryStoreCode(code)
				}
				if err == nil {
					a.state.Memory.Store.Records = 0
					for _, source := range application.MemorySources {
						status := a.state.Memory.Source(source)
						status.Records = counts[domain.EvidenceSourceKind(source)]
						a.state.Memory.Store.Records += status.Records
						a.projectMemorySource(status)
					}
				}
				for target, count := range delivery {
					t := m.targets[string(target.Kind)]
					if t.credentials.ID == target.ID && !t.busy {
						t.status.Pending, t.status.Delivered = count.pending, count.delivered
					}
				}
				a.projectMemoryTargets()
			}
			if m.countAgain {
				m.countAgain = false
				a.refreshMemoryCounts()
			}
		})
	}()
}

func (a *App) projectMemorySource(status runtime.MemorySourceStatus) {
	var states []runtime.MemorySourceStatus
	for _, source := range application.MemorySources {
		if status.Source == source {
			states = append(states, status)
		} else {
			states = append(states, a.state.Memory.Source(source))
		}
	}
	a.state.Memory.Sources = states
}

func (a *App) deleteMemory(remote bool) {
	m := a.portal
	if m == nil || m.store == nil || a.state.Memory.Store.Deleting {
		return
	}
	a.state.Memory.Store.Deleting = true
	a.resetMemoryProcessing()
	a.resetMemoryCapture()
	for _, cancel := range m.verifications {
		cancel()
	}
	m.deletePending, m.deleteRemote = true, remote
	a.runPendingMemoryDelete()
}

func (a *App) runPendingMemoryDelete() {
	m := a.portal
	if !m.deletePending {
		return
	}
	for _, target := range m.targets {
		if target.busy {
			return
		}
	}
	m.deletePending = false
	remote := m.deleteRemote
	destinations := a.memoryDestinations()
	if remote {
		for _, dest := range destinations {
			m.targets[string(dest.Target.Kind)].status.Deletion = runtime.MemoryDeletionRequested
		}
		a.projectMemoryTargets()
	}
	go func() {
		err := m.store.DeleteAll(m.ctx)
		code := a.recordMemoryFailure("delete", "", "", err)
		if remote {
			for _, dest := range destinations {
				id := string(dest.Target.Kind)
				ctx, cancel := context.WithTimeout(m.ctx, memoryRequestTimeout)
				err := m.gateways.Delete(ctx, dest.Target)
				cancel()
				result := runtime.MemoryDeletionDone
				switch {
				case errors.Is(err, ports.MemoryCodeUnsupported):
					result = runtime.MemoryDeletionUnsupported
				case err != nil:
					result = runtime.MemoryDeletionFailed
				}
				a.recordMemoryFailure("delete", "", id, err)
				a.post(func() {
					m.targets[id].status.Deletion = result
					a.projectMemoryTargets()
				})
			}
		}
		a.post(func() {
			a.state.Memory.Store.Deleting = false
			a.state.Memory.Store.Failure = memoryStoreCode(code)
			a.state.Memory.Suggestions = nil
			if err == nil {
				m.scope = ports.MemoryScope{}
				for _, agent := range m.agents {
					agent.status.Records = 0
					if !agent.since.IsZero() {
						agent.restore, agent.dirty = true, true
					}
				}
				a.projectMemoryAgents()
			}
			a.refreshMemoryCounts()
		})
	}()
}

func memoryStoreCode(code string) string {
	switch code {
	case "", runtime.MemoryCodeStoreKey, runtime.MemoryCodeStoreCorrupt, runtime.MemoryCodeStoreIO, runtime.MemoryCodeStore:
		return code
	default:
		return runtime.MemoryCodeStoreIO
	}
}

func memoryTargetCode(code string) string {
	switch code {
	case "", runtime.MemoryCodeAddress, runtime.MemoryCodeUnreachable, runtime.MemoryCodeRejected,
		runtime.MemoryCodePayloadRejected, runtime.MemoryCodeHealth, runtime.MemoryCodeRemote, runtime.MemoryCodeStore:
		return code
	case "TIMEOUT":
		return runtime.MemoryCodeUnreachable
	default:
		return runtime.MemoryCodeStoreIO
	}
}
