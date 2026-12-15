package nowledge

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/internal/gateway"
)

type Connection = gateway.Connection
type Resolve = gateway.Resolve

// ThreadStore persists the server thread identifier by connection and stable
// local thread ID. An absent binding is represented by an empty ID.
type ThreadStore interface {
	LoadThread(context.Context, ports.MemoryTarget, string) (string, error)
	SaveThread(context.Context, ports.MemoryTarget, string, string) error
}

type Gateway struct {
	client  *http.Client
	resolve Resolve
	threads ThreadStore
	space   string
	gate    chan struct{}
}

var _ ports.MemoryGateway = (*Gateway)(nil)

func New(client *http.Client, resolve Resolve, threads ThreadStore, spaceID string) *Gateway {
	if spaceID == "" {
		spaceID = "default"
	}
	return &Gateway{client: client, resolve: resolve, threads: threads, space: spaceID, gate: make(chan struct{}, 1)}
}

func (g *Gateway) Health(ctx context.Context, target ports.MemoryTarget) error {
	conn, err := gateway.Open(ctx, target, domain.MemoryTargetNowledge, g.resolve)
	if err != nil {
		return err
	}
	var health struct {
		Status    string
		Connected bool `json:"database_connected"`
		Ready     bool `json:"services_ready"`
	}
	if err := gateway.Request(ctx, g.client, conn, http.MethodGet, "/health", nil, &health, http.StatusOK, true); err != nil {
		return err
	}
	if strings.TrimSpace(health.Status) == "" || !health.Connected || !health.Ready {
		return ports.MemoryCodeHealth
	}
	return nil
}

func (g *Gateway) Capabilities(ctx context.Context, target ports.MemoryTarget) (ports.MemoryGatewayCapabilities, error) {
	if _, err := gateway.Open(ctx, target, domain.MemoryTargetNowledge, g.resolve); err != nil {
		return ports.MemoryGatewayCapabilities{}, err
	}
	// The documented APIs commit one source or one message at a time.
	return ports.MemoryGatewayCapabilities{MaxCaptureBatch: 1, Recall: true}, nil
}

func (g *Gateway) Capture(ctx context.Context, target ports.MemoryTarget, records []domain.Evidence) error {
	conn, err := gateway.Open(ctx, target, domain.MemoryTargetNowledge, g.resolve)
	if err != nil {
		return err
	}
	if len(records) > 1 {
		return ports.MemoryCodePayloadRejected
	}
	for _, record := range records {
		if record.Validate() != nil || strings.TrimSpace(record.Text) == "" {
			return ports.MemoryCodePayloadRejected
		}
		if record.SourceKind == domain.EvidenceAgents {
			return g.appendTurn(ctx, target, conn, record)
		}
		input := struct {
			Name    string `json:"name"`
			Content string `json:"content"`
			Space   string `json:"space_id"`
		}{record.SourceID, record.Text, g.space}
		var result struct {
			SourceID string `json:"source_id"`
		}
		if err := gateway.Request(ctx, g.client, conn, http.MethodPost, "/sources/ingest/content", input, &result, http.StatusOK, false); err != nil {
			return err
		}
		if result.SourceID == "" {
			return ports.MemoryCodeHealth
		}
	}
	return nil
}

type message struct {
	Role    domain.AgentRole `json:"role"`
	Content string           `json:"content"`
}

func (g *Gateway) appendTurn(ctx context.Context, target ports.MemoryTarget, conn Connection, record domain.Evidence) error {
	if record.AgentRole != domain.AgentRoleUser && record.AgentRole != domain.AgentRoleAssistant {
		return ports.MemoryCodePayloadRejected
	}
	if g.threads == nil {
		return ports.MemoryCodeHealth
	}
	localID := fmt.Sprintf("arion-%x", sha256.Sum256(fmt.Appendf(nil, "%q%q%q", g.space, record.AgentClient, record.AgentSession)))
	id, err := g.thread(ctx, target, conn, localID)
	if err != nil {
		return err
	}
	input := struct {
		Messages []message `json:"messages"`
		Key      string    `json:"idempotency_key"`
		Space    string    `json:"space_id"`
	}{[]message{{record.AgentRole, record.Text}}, record.SourceID, g.space}
	var response struct {
		Success  bool
		ThreadID string `json:"thread_id"`
	}
	path := "/threads/" + url.PathEscape(id) + "/append"
	if err := gateway.Request(ctx, g.client, conn, http.MethodPost, path, input, &response, http.StatusOK, false); err != nil {
		return err
	}
	if !response.Success || response.ThreadID == "" {
		return ports.MemoryCodeHealth
	}
	return nil
}

func (g *Gateway) thread(ctx context.Context, target ports.MemoryTarget, conn Connection, localID string) (string, error) {
	select {
	case g.gate <- struct{}{}:
		defer func() { <-g.gate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	id, err := g.threads.LoadThread(ctx, target, localID)
	if err != nil {
		return "", bindingError(ctx)
	}
	if id != "" {
		return id, nil
	}
	input := struct {
		ID       string    `json:"thread_id"`
		Messages []message `json:"messages"`
		Space    string    `json:"space_id"`
	}{localID, []message{}, g.space}
	var response struct {
		Thread struct {
			ID string `json:"thread_id"`
		}
	}
	if err := gateway.Request(ctx, g.client, conn, http.MethodPost, "/threads", input, &response, http.StatusOK, false); err != nil {
		return "", err
	}
	id = response.Thread.ID
	if strings.TrimSpace(id) == "" || id == "." || id == ".." {
		return "", ports.MemoryCodeHealth
	}
	if err := g.threads.SaveThread(ctx, target, localID, id); err != nil {
		return "", bindingError(ctx)
	}
	return id, nil
}

func bindingError(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ports.MemoryCodeHealth
}

func (g *Gateway) Recall(ctx context.Context, target ports.MemoryTarget, request ports.MemoryRecallRequest) ([]domain.Evidence, error) {
	if !request.Deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, request.Deadline)
		defer cancel()
	}
	conn, err := gateway.Open(ctx, target, domain.MemoryTargetNowledge, g.resolve)
	if err != nil {
		return nil, err
	}
	input := struct {
		Query string `json:"query"`
		Space string `json:"space_id"`
	}{gateway.ScopedQuery(request), g.space}
	var items []struct {
		Memory struct {
			ID, Content string
			CreatedAt   time.Time `json:"created_at"`
			Metadata    struct {
				SourceKind domain.EvidenceSourceKind `json:"source_kind"`
			}
		}
	}
	if err := gateway.Request(ctx, g.client, conn, http.MethodPost, "/memories/search", input, &items, http.StatusOK, false); err != nil {
		return nil, err
	}
	if items == nil {
		return nil, ports.MemoryCodeHealth
	}
	result := make([]domain.Evidence, 0, len(items))
	for _, item := range items {
		mem := item.Memory
		if mem.ID == "" || mem.Content == "" {
			return nil, ports.MemoryCodeHealth
		}
		result = append(result, domain.Evidence{
			SourceID: mem.ID, Text: mem.Content, CapturedAt: mem.CreatedAt, SourceKind: mem.Metadata.SourceKind,
		})
	}
	return result, nil
}

func (g *Gateway) Delete(ctx context.Context, target ports.MemoryTarget) error {
	if _, err := gateway.Open(ctx, target, domain.MemoryTargetNowledge, g.resolve); err != nil {
		return err
	}
	return ports.MemoryCodeUnsupported
}
