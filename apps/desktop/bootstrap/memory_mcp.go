package bootstrap

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"

	"arion.local/core/application"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/diagnostics"
	"arion.local/desktop/infrastructure/memorymcp"
	"arion.local/desktop/ui/shared/runtime"
)

func (a *App) syncMemoryMCP() {
	m := a.portal
	if m == nil || m.ctx == nil {
		return
	}
	a.noteMCP()
	if !a.state.Preferences.Memory.MCP {
		if m.mcpStop != nil || m.mcpOpening || a.state.Memory.MCP != (runtime.MemoryMCP{}) {
			a.stopMemoryMCP()
		}
		return
	}
	if m.mcpStop != nil || m.mcpOpening {
		return
	}
	m.mcpOpening = true
	go a.openMemoryMCP(m.mcpGen, a.opts.DataDir)
}

func (a *App) stopMemoryMCP() {
	m := a.portal
	m.mcpGen++
	m.mcpOpening = false
	if m.mcpStop != nil {
		m.mcpStop()
		m.mcpStop = nil
	}
	a.state.Memory.MCP = runtime.MemoryMCP{}
}

func (a *App) openMemoryMCP(gen uint64, dataDir string) {
	path, err := memorymcp.SocketPath(dataDir)
	var ln net.Listener
	if err == nil {
		ln, err = memorymcp.Listen(path)
	}
	code := ""
	if err != nil {
		code = runtime.MemoryCodePort
		if ln != nil {
			closeErr := ln.Close()
			ln = nil
			if closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
				err = errors.Join(err, closeErr)
			}
		}
	}
	a.post(func() {
		m := a.portal
		if gen != m.mcpGen || !a.state.Preferences.Memory.MCP || m.ctx.Err() != nil {
			a.closeMCPListener(ln)
			m.mcpOpening = false
			return
		}
		m.mcpOpening = false
		if code != "" {
			a.state.Memory.MCP = runtime.MemoryMCP{Failure: code}
			a.recordMCP(code)
			return
		}
		ctx, cancel := context.WithCancel(m.ctx)
		m.mcpStop = cancel
		a.state.Memory.MCP = runtime.MemoryMCP{Command: memoryMCPCommand()}
		go func() {
			serveErr := memorymcp.Serve(ctx, ln, memoryMCP{a})
			if serveErr != nil && ctx.Err() == nil {
				a.post(func() {
					if gen != a.portal.mcpGen || !a.state.Preferences.Memory.MCP {
						return
					}
					if a.portal.mcpStop != nil {
						a.portal.mcpStop()
						a.portal.mcpStop = nil
					}
					a.state.Memory.MCP.Failure = runtime.MemoryCodePort
					a.recordMCP(runtime.MemoryCodePort)
				})
			}
		}()
	})
}

func (a *App) closeMCPListener(ln net.Listener) {
	if ln == nil {
		return
	}
	if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		a.recordMCP(runtime.MemoryCodePort)
	}
}

func (a *App) noteMCP() {
	m := a.portal
	if m == nil {
		return
	}
	var targets []application.MemoryDestination
	var gateway ports.MemoryGateway
	if m.gateways != nil {
		gateway = m.gateways
		for _, id := range runtime.MemoryTargets {
			target := m.targets[id]
			if target != nil && target.status.Phase == runtime.MemoryConnected && target.credentials.ID != "" {
				targets = append(targets, target.credentials.destination(id))
			}
		}
	}
	m.mcpMu.Lock()
	m.mcpOn = a.state.Preferences.Memory.Enabled
	m.mcpStore = m.store
	m.mcpGateway = gateway
	m.mcpTargets = targets
	m.mcpMu.Unlock()
}

func (a *App) recordMCP(code string) {
	if code == "" {
		return
	}
	a.recordEntry(diagnostics.Entry{Event: "memory_failed", Memory: &diagnostics.MemoryDiagnostic{Operation: "mcp", Failure: code}})
}

func memoryMCPCommand() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "arion mcp"
	}
	if strings.ContainsAny(exe, " \t") {
		return strconv.Quote(exe) + " mcp"
	}
	return exe + " mcp"
}

type memoryMCP struct{ a *App }

func (c memoryMCP) Call(ctx context.Context, call memorymcp.Call) (any, error) {
	m := c.a.portal
	m.mcpMu.Lock()
	prefs := application.MemoryPreferences{Enabled: m.mcpOn}
	store := m.mcpStore
	gateway := m.mcpGateway
	targets := append([]application.MemoryDestination(nil), m.mcpTargets...)
	m.mcpMu.Unlock()
	query := application.MCPQuery{
		Query: call.Query, Target: call.Target,
		Scope: ports.MemoryScope{AppID: call.AppID, Host: call.Host, Repository: call.Repository},
	}
	switch call.Name {
	case "search_evidence":
		if prefs.Enabled && store == nil {
			return nil, errors.New("STORE_IO")
		}
		return application.SearchEvidence(ctx, prefs, store, query)
	case "recall":
		return application.RecallEvidence(ctx, prefs, gateway, targets, query)
	default:
		return nil, errors.New("NOT_FOUND")
	}
}
