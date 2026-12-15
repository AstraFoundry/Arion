package bootstrap

import (
	"context"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/desktop/ui/shared/runtime"
)

type memoryAgent struct {
	status  runtime.MemoryAgentStatus
	since   time.Time
	restore bool
	dirty   bool
	busy    bool
	cancel  context.CancelFunc
}

func (a *App) configureMemoryAgents(before, next application.MemoryPreferences, startup bool) {
	m := a.portal
	for _, client := range application.AgentClients {
		agent := m.agents[client]
		if !startup && before.AgentOn(client) == next.AgentOn(client) {
			continue
		}
		if agent.cancel != nil {
			agent.cancel()
		}
		agent.since = time.Time{}
		if next.AgentOn(client) {
			agent.since = time.Now().UTC()
		}
		agent.restore = startup && next.AgentOn(client)
		agent.dirty = true
	}
}

func (a *App) scheduleMemoryAgents() {
	m := a.portal
	if m.tailer == nil {
		return
	}
	prefs := a.state.Preferences.Memory
	targets := a.memoryCaptureTargets(domain.EvidenceAgents)
	for _, client := range application.AgentClients {
		agent := m.agents[client]
		if agent.busy {
			continue
		}
		agent.busy = true
		parent := m.sourceWork[runtime.MemorySourceAgents].ctx
		ctx, cancel := context.WithCancel(parent)
		agent.cancel = cancel
		since, restore, dirty := agent.since, agent.restore, agent.dirty
		go func() {
			defer cancel()
			present, probeErr := m.tailer.Present(client)
			activation := since
			var err error
			if dirty {
				activation, err = m.agentStore.AgentActivation(ctx, client, since, restore)
			}
			saved := err == nil
			count := 0
			if err == nil {
				err = probeErr
			}
			if err == nil && present && !activation.IsZero() {
				err = m.tailer.Scan(ctx, client, activation, func(ctx context.Context, records []domain.Evidence) error {
					for _, record := range records {
						reason := application.CaptureAgentAssistantReply
						if record.AgentRole == domain.AgentRoleUser {
							reason = application.CaptureAgentUserPrompt
						}
						added, err := m.capture.Capture(ctx, prefs, application.CaptureEvent{Evidence: record, Reason: reason}, targets)
						if err != nil {
							return err
						}
						count += added
					}
					return nil
				})
			}
			code := a.recordMemoryFailure("agents", runtime.MemorySourceAgents, "", err)
			a.post(func() {
				agent.busy = false
				agent.cancel = nil
				if agent.since == since && parent.Err() == nil {
					if saved {
						agent.since, agent.restore, agent.dirty = activation, false, false
					}
					agent.status.Detected = present
					agent.status.Failure = code
					agent.status.Records += count
					a.projectMemoryAgents()
				}
				if count > 0 {
					a.memoryEvidenceChanged()
				}
			})
		}()
	}
}

func (a *App) projectMemoryAgents() {
	var states []runtime.MemoryAgentStatus
	for _, client := range application.AgentClients {
		states = append(states, a.portal.agents[client].status)
	}
	a.state.Memory.Agents = states
}
