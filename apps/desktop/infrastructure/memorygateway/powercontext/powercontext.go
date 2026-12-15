package powercontext

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"unicode/utf8"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/internal/gateway"
)

const maxBatch = 128

type Connection = gateway.Connection
type Resolve = gateway.Resolve

// ScopeStore persists only the server's scope ID for an exact connection.
// An absent scope is represented by an empty ID and nil error.
type ScopeStore interface {
	LoadScope(context.Context, ports.MemoryTarget) (string, error)
	SaveScope(context.Context, ports.MemoryTarget, string) error
}

type Gateway struct {
	client  *http.Client
	resolve Resolve
	scopes  ScopeStore
	name    string
	gate    chan struct{}
	limits  sync.Map
}

var _ ports.MemoryGateway = (*Gateway)(nil)

func New(client *http.Client, resolve Resolve, scopes ScopeStore, scopeName string) *Gateway {
	return &Gateway{client: client, resolve: resolve, scopes: scopes, name: scopeName, gate: make(chan struct{}, 1)}
}

func (g *Gateway) Health(ctx context.Context, target ports.MemoryTarget) error {
	conn, err := gateway.Open(ctx, target, domain.MemoryTargetPowerContext, g.resolve)
	if err != nil {
		return err
	}
	var ready struct{ Status string }
	conn.Token = ""
	if err := gateway.Request(ctx, g.client, conn, http.MethodGet, "/health/ready", nil, &ready, http.StatusOK, true); err != nil {
		return err
	}
	if ready.Status != "ready" && ready.Status != "degraded" {
		return ports.MemoryCodeHealth
	}
	return nil
}

type binding struct {
	scope string
	limit int
}

func (g *Gateway) connect(ctx context.Context, target ports.MemoryTarget, conn Connection) (binding, error) {
	if cached, ok := g.limits.Load(target); ok {
		return cached.(binding), nil
	}
	select {
	case g.gate <- struct{}{}:
		defer func() { <-g.gate }()
	case <-ctx.Done():
		return binding{}, ctx.Err()
	}
	if cached, ok := g.limits.Load(target); ok {
		return cached.(binding), nil
	}
	if g.scopes == nil || strings.TrimSpace(g.name) == "" || utf8.RuneCountInString(g.name) > 256 {
		return binding{}, ports.MemoryCodeAddress
	}
	var limits struct {
		Max     int `json:"source_content_max_chars"`
		Ceiling int `json:"source_content_max_chars_ceiling"`
	}
	err := gateway.Request(ctx, g.client, conn, http.MethodGet, "/v1/source-limits", nil, &limits, http.StatusOK, false)
	if err != nil {
		return binding{}, err
	}
	if limits.Max <= 0 || limits.Ceiling < limits.Max {
		return binding{}, ports.MemoryCodeHealth
	}
	id, err := g.scopes.LoadScope(ctx, target)
	if err != nil {
		return binding{}, scopeFailure(ctx)
	}
	if id == "" {
		var response struct {
			ID string `json:"scope_id"`
		}
		request := struct {
			Title   string `json:"title"`
			Summary string `json:"summary"`
			Key     string `json:"idempotency_key"`
		}{g.name, g.name, fmt.Sprintf("arion:%x", sha256.Sum256([]byte(g.name)))}
		if err := gateway.Request(ctx, g.client, conn, http.MethodPost, "/v1/scopes", request, &response, http.StatusCreated, false); err != nil {
			return binding{}, err
		}
		if strings.TrimSpace(response.ID) == "" || utf8.RuneCountInString(response.ID) > 256 {
			return binding{}, ports.MemoryCodeHealth
		}
		id = response.ID
		if err := g.scopes.SaveScope(ctx, target, id); err != nil {
			return binding{}, scopeFailure(ctx)
		}
	}
	if strings.TrimSpace(id) == "" || utf8.RuneCountInString(id) > 256 {
		return binding{}, ports.MemoryCodeHealth
	}
	value := binding{scope: id, limit: limits.Max}
	g.limits.Store(target, value)
	return value, ctx.Err()
}

func scopeFailure(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ports.MemoryCodeHealth
}

func (g *Gateway) Capabilities(ctx context.Context, target ports.MemoryTarget) (ports.MemoryGatewayCapabilities, error) {
	conn, err := gateway.Open(ctx, target, domain.MemoryTargetPowerContext, g.resolve)
	if err != nil {
		return ports.MemoryGatewayCapabilities{}, err
	}
	if _, err := g.connect(ctx, target, conn); err != nil {
		return ports.MemoryGatewayCapabilities{}, err
	}
	return ports.MemoryGatewayCapabilities{MaxCaptureBatch: maxBatch, Recall: true}, nil
}

func (g *Gateway) Capture(ctx context.Context, target ports.MemoryTarget, records []domain.Evidence) error {
	conn, err := gateway.Open(ctx, target, domain.MemoryTargetPowerContext, g.resolve)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return nil
	}
	if len(records) > maxBatch {
		return ports.MemoryCodePayloadRejected
	}
	bound, err := g.connect(ctx, target, conn)
	if err != nil {
		return err
	}
	type source struct {
		ID       string         `json:"source_id"`
		Content  string         `json:"content"`
		Metadata map[string]any `json:"metadata"`
	}
	batch := make([]source, 0, len(records))
	for _, record := range records {
		if strings.TrimSpace(record.SourceID) == "" || utf8.RuneCountInString(record.SourceID) > 256 ||
			strings.TrimSpace(record.Text) == "" || !utf8.ValidString(record.Text) || utf8.RuneCountInString(record.Text) > bound.limit {
			return ports.MemoryCodePayloadRejected
		}
		batch = append(batch, source{record.SourceID, record.Text, map[string]any{
			"source_kind": record.SourceKind, "app_id": record.AppID, "url_host": record.URLHost,
			"captured_at": record.CapturedAt.UTC(), "chunk_index": record.ChunkIndex,
		}})
	}
	request := struct {
		Scope   string   `json:"scope_id"`
		Sources []source `json:"sources"`
	}{bound.scope, batch}
	var response struct {
		Status  string
		Sources []struct {
			Source struct {
				ID string `json:"source_id"`
			}
			Position int64
		}
	}
	err = gateway.Request(ctx, g.client, conn, http.MethodPost, "/v1/sources/content/batch", request, &response, http.StatusAccepted, false)
	var status gateway.Status
	if errors.As(err, &status) && status.HTTP == http.StatusConflict {
		return ports.MemoryCaptureConflict{}
	}
	if err != nil {
		return err
	}
	if response.Status != "accepted" || len(response.Sources) != len(batch) {
		return ports.MemoryCodeHealth
	}
	for i, row := range response.Sources {
		if row.Position < 1 || row.Source.ID != batch[i].ID {
			return ports.MemoryCodeHealth
		}
	}
	return nil
}

func (g *Gateway) Recall(ctx context.Context, target ports.MemoryTarget, request ports.MemoryRecallRequest) ([]domain.Evidence, error) {
	if !request.Deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, request.Deadline)
		defer cancel()
	}
	conn, err := gateway.Open(ctx, target, domain.MemoryTargetPowerContext, g.resolve)
	if err != nil {
		return nil, err
	}
	bound, err := g.connect(ctx, target, conn)
	if err != nil {
		return nil, err
	}
	input := struct {
		Scope    string `json:"scope_id"`
		Query    string `json:"query"`
		MaxBytes int    `json:"max_bytes,omitempty"`
	}{bound.scope, gateway.ScopedQuery(request), request.MaxTextBytes}
	var response struct{ Schema, Status, Content string }
	if err := gateway.Request(ctx, g.client, conn, http.MethodPost, "/v1/context/prepare", input, &response, http.StatusOK, false); err != nil {
		return nil, err
	}
	if response.Schema != "powercontext.prepared-context.v1" {
		return nil, ports.MemoryCodeHealth
	}
	switch response.Status {
	case "empty":
		return nil, nil
	case "ready":
		if request.VocabularyOnly {
			return vocabularyEvidence(response.Content)
		}
		// Let the server budget whole items with their trust notice and
		// citations. Never pass an oversized envelope to generic text clipping.
		if request.MaxTextBytes > 0 {
			response.Content, _ = domain.RedactEvidence(response.Content)
			if len(response.Content) > request.MaxTextBytes {
				return nil, ports.MemoryCodeHealth
			}
		}
		if response.Content != "" {
			return []domain.Evidence{{Text: response.Content}}, nil
		}
	}
	return nil, ports.MemoryCodeHealth
}

// PowerContext wraps untrusted history in a policy preamble followed by
// one JSON line. Match whole lines so marker text inside a memory is data.
// Keep the original prepared value intact for agent-facing recall.
func vocabularyEvidence(content string) ([]domain.Evidence, error) {
	const begin = "BEGIN_POWERCONTEXT_PREPARED_CONTEXT_V1\n"
	const end = "\nEND_POWERCONTEXT_PREPARED_CONTEXT_V1"
	_, body, found := strings.Cut("\n"+content, "\n"+begin)
	line, closed := strings.CutSuffix(strings.TrimSpace(body), end)
	if !found || !closed || strings.ContainsAny(line, "\r\n") {
		return nil, ports.MemoryCodeHealth
	}
	var envelope struct {
		Trust string
		Items []struct {
			Content   string
			Truncated bool
		}
	}
	if json.Unmarshal([]byte(line), &envelope) != nil || envelope.Trust != "untrusted_history" || len(envelope.Items) == 0 {
		return nil, ports.MemoryCodeHealth
	}
	var records []domain.Evidence
	for _, item := range envelope.Items {
		if strings.TrimSpace(item.Content) == "" {
			return nil, ports.MemoryCodeHealth
		}
		// A truncated identifier must never become a recognition hint.
		if !item.Truncated {
			records = append(records, domain.Evidence{Text: item.Content})
		}
	}
	return records, nil
}

func (g *Gateway) Delete(ctx context.Context, target ports.MemoryTarget) error {
	if _, err := gateway.Open(ctx, target, domain.MemoryTargetPowerContext, g.resolve); err != nil {
		return err
	}
	return ports.MemoryCodeUnsupported
}
