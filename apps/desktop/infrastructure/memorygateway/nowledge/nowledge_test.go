package nowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/internal/contracttest"
)

type threadKey struct {
	target ports.MemoryTarget
	local  string
}

type fixtureThreads map[threadKey]string

func (s fixtureThreads) LoadThread(_ context.Context, target ports.MemoryTarget, local string) (string, error) {
	return s[threadKey{target, local}], nil
}

func (s fixtureThreads) SaveThread(_ context.Context, target ports.MemoryTarget, local, remote string) error {
	s[threadKey{target, local}] = remote
	return nil
}

func TestDocumentedContracts(t *testing.T) {
	var creates, appends, ingests atomic.Int32
	client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer placeholder-key" {
			t.Error("missing gateway authorization")
		}
		var body map[string]any
		if r.Method == http.MethodPost && json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid JSON request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /health":
			fmt.Fprint(w, `{"status":"healthy","version":"fixture","database_connected":true,"services_ready":true}`)
		case "POST /sources/ingest/content":
			if body["name"] != "placeholder-source" || body["content"] != "Placeholder evidence" || body["space_id"] != "test-space" {
				t.Error("invalid evidence ingestion")
			}
			duplicate := ingests.Add(1) > 1
			fmt.Fprintf(w, `{"source_id":"server-source","original_name":"placeholder-source","is_duplicate":%t}`, duplicate)
		case "POST /threads":
			creates.Add(1)
			messages, ok := body["messages"].([]any)
			if body["thread_id"] == "" || !ok || len(messages) != 0 || body["space_id"] != "test-space" {
				t.Error("invalid thread creation")
			}
			fmt.Fprint(w, `{"thread":{"id":"internal-id","thread_id":"returned-thread","storage_id":"storage-id"},"messages":[]}`)
		case "POST /threads/returned-thread/append":
			messages, ok := body["messages"].([]any)
			if !ok || len(messages) != 1 || body["idempotency_key"] != "placeholder-turn" || body["space_id"] != "test-space" {
				t.Error("invalid append request")
			} else if msg, ok := messages[0].(map[string]any); !ok || msg["role"] != "assistant" || msg["content"] != "Placeholder reply" {
				t.Error("invalid message")
			}
			added := 0
			if appends.Add(1) == 1 {
				added = 1
			}
			fmt.Fprintf(w, `{"success":true,"thread_id":"returned-thread","messages_added":%d,"total_messages":1}`, added)
		case "POST /memories/search":
			if body["space_id"] != "test-space" || body["query"] != "Placeholder query\nexample.app" {
				t.Error("invalid recall request")
			}
			fmt.Fprint(w, `[{"memory":{"id":"result-id","content":"Placeholder memory","created_at":"2026-01-01T00:00:00Z","metadata":{"source_kind":"selection"}},"similarity_score":0.9}]`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	ctx := context.Background()
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "placeholder-target"}
	resolve := func(context.Context, ports.MemoryTarget) (Connection, error) {
		return Connection{Endpoint: contracttest.Endpoint, Token: "placeholder-key"}, nil
	}
	bindings := fixtureThreads{}
	gateway := New(client, resolve, bindings, "test-space")
	if err := gateway.Health(ctx, target); err != nil {
		t.Fatal(err)
	}
	capabilities, err := gateway.Capabilities(ctx, target)
	if err != nil || capabilities.MaxCaptureBatch != 1 || !capabilities.Recall || capabilities.Delete {
		t.Fatalf("capabilities = %+v, %v", capabilities, err)
	}
	selection := domain.Evidence{SourceKind: domain.EvidenceSelection, SourceID: "placeholder-source", Text: "Placeholder evidence", CapturedAt: time.Unix(100, 0)}
	turn := domain.Evidence{
		SourceKind: domain.EvidenceAgents, SourceID: "placeholder-turn", Text: "Placeholder reply",
		CapturedAt: selection.CapturedAt, AgentSession: "session-id", AgentClient: "codex", AgentTurn: "turn-id", AgentRole: domain.AgentRoleAssistant,
	}
	for range 2 {
		for _, record := range []domain.Evidence{selection, turn} {
			if err := gateway.Capture(ctx, target, []domain.Evidence{record}); err != nil {
				t.Fatal(err)
			}
		}
		gateway = New(client, resolve, bindings, "test-space")
	}
	if creates.Load() != 1 || appends.Load() != 2 || ingests.Load() != 2 {
		t.Fatal("source replay or thread binding did not round trip")
	}
	results, err := gateway.Recall(ctx, target, ports.MemoryRecallRequest{Query: "Placeholder query", Scope: ports.MemoryScope{AppID: "example.app"}})
	if err != nil || len(results) != 1 || results[0].SourceID != "result-id" ||
		results[0].SourceKind != domain.EvidenceSelection || results[0].CapturedAt.IsZero() {
		t.Fatalf("recall = %+v, %v", results, err)
	}
	expired := ports.MemoryRecallRequest{Deadline: time.Now().Add(-time.Second)}
	if _, err := gateway.Recall(ctx, target, expired); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired recall = %v", err)
	}
	if err := gateway.Delete(ctx, target); !errors.Is(err, ports.MemoryCodeUnsupported) {
		t.Fatalf("delete = %v", err)
	}
}
