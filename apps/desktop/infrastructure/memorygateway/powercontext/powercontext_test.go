package powercontext

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/internal/contracttest"
)

type fixtureScopes map[ports.MemoryTarget]string

func (s fixtureScopes) LoadScope(_ context.Context, target ports.MemoryTarget) (string, error) {
	return s[target], nil
}

func (s fixtureScopes) SaveScope(_ context.Context, target ports.MemoryTarget, id string) error {
	s[target] = id
	return nil
}

func TestDocumentedContracts(t *testing.T) {
	ctx := context.Background()
	var scopes, limits, captures atomic.Int32
	var saved string
	client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/health/ready" && r.Header.Get("Authorization") != "Bearer placeholder-key" {
			t.Error("missing gateway authorization")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /health/ready":
			if r.Header.Get("Authorization") != "" {
				t.Error("public probe received credential")
			}
			fmt.Fprint(w, `{"status":"ready","checks":[]}`)
		case "GET /v1/source-limits":
			limits.Add(1)
			fmt.Fprint(w, `{"source_content_max_chars":32,"source_content_max_chars_ceiling":1000000}`)
		case "POST /v1/scopes":
			scopes.Add(1)
			var scope map[string]string
			if json.NewDecoder(r.Body).Decode(&scope) != nil || scope["title"] != "Example scope" || scope["summary"] == "" ||
				!strings.HasPrefix(scope["idempotency_key"], "arion:") {
				t.Error("invalid scope request")
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"scope_id":"bound-scope","title":"Example scope","version":1}`)
		case "POST /v1/sources/content/batch":
			var batch struct {
				Scope   string `json:"scope_id"`
				Sources []struct {
					ID       string `json:"source_id"`
					Content  string
					Metadata map[string]any
				}
			}
			if json.NewDecoder(r.Body).Decode(&batch) != nil || batch.Scope != "bound-scope" ||
				len(batch.Sources) != 1 || batch.Sources[0].ID != "example-1" {
				t.Error("invalid batch request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			data, _ := json.Marshal(batch.Sources[0])
			if captures.Add(1) == 1 {
				saved = string(data)
			} else if string(data) != saved {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"message":"placeholder conflict"}`)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"status":"accepted","sources":[{"source":{"name":"example","source_id":"example-1"},"position":1}]}`)
		case "POST /v1/context/prepare":
			var request map[string]string
			if json.NewDecoder(r.Body).Decode(&request) != nil || request["scope_id"] != "bound-scope" || request["query"] != "Placeholder query\nexample.app" {
				t.Error("invalid recall request")
			}
			fmt.Fprint(w, `{"schema":"powercontext.prepared-context.v1","status":"ready","content":"Placeholder context","content_bytes":19}`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	bindings := fixtureScopes{}
	resolve := func(context.Context, ports.MemoryTarget) (Connection, error) {
		return Connection{Endpoint: contracttest.Endpoint, Token: "placeholder-key"}, nil
	}
	gateway := New(client, resolve, bindings, "Example scope")
	target := ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "placeholder-target"}
	if err := gateway.Health(ctx, target); err != nil {
		t.Fatal(err)
	}
	capabilities, err := gateway.Capabilities(ctx, target)
	if err != nil || capabilities.MaxCaptureBatch != 128 || !capabilities.Recall || capabilities.Delete {
		t.Fatalf("capabilities = %+v, %v", capabilities, err)
	}
	record := domain.Evidence{SourceID: "example-1", SourceKind: domain.EvidenceSelection, Text: "Placeholder content", CapturedAt: time.Unix(100, 0)}
	for range 2 {
		if err := gateway.Capture(ctx, target, []domain.Evidence{record}); err != nil {
			t.Fatal(err)
		}
	}
	record.AppID = "changed.example"
	var conflict ports.MemoryCaptureConflict
	err = gateway.Capture(ctx, target, []domain.Evidence{record})
	if !errors.Is(err, ports.MemoryCodePayloadRejected) || !errors.As(err, &conflict) {
		t.Fatalf("immutable replay = %v", err)
	}
	record.Text = strings.Repeat("例", 33)
	for _, batch := range [][]domain.Evidence{{record}, make([]domain.Evidence, 129)} {
		if err := gateway.Capture(ctx, target, batch); !errors.Is(err, ports.MemoryCodePayloadRejected) {
			t.Fatalf("invalid capture = %v", err)
		}
	}
	if captures.Load() != 3 {
		t.Fatal("preflight sent an invalid batch")
	}
	gateway = New(client, resolve, bindings, "Example scope")
	result, err := gateway.Recall(ctx, target, ports.MemoryRecallRequest{
		Query: "Placeholder query", Scope: ports.MemoryScope{AppID: "example.app"}, Deadline: time.Now().Add(time.Second),
	})
	if err != nil || len(result) != 1 || result[0].Text != "Placeholder context" {
		t.Fatalf("recall = %+v, %v", result, err)
	}
	if scopes.Load() != 1 || limits.Load() != 2 {
		t.Fatal("scope or limits were not resolved per connection")
	}
	if err := gateway.Delete(ctx, target); !errors.Is(err, ports.MemoryCodeUnsupported) {
		t.Fatalf("delete = %v", err)
	}
}

func TestVocabularyRecallSeparatesPolicyAndCitations(t *testing.T) {
	const prefix = "PolicyPreamble\n\nBEGIN_POWERCONTEXT_PREPARED_CONTEXT_V1\n"
	const suffix = "\nEND_POWERCONTEXT_PREPARED_CONTEXT_V1"
	const payload = `{"trust":"untrusted_history","items":[{"citation":{"artifact_ref":{"artifact_id":"art_123"}},"content":"AuroraMap\n新词","truncated":false},{"content":"TruncatedAPI","truncated":true},{"content":"RepoName"}]}`
	content := prefix + payload + suffix
	client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/context/prepare" {
			t.Fatal(r.URL.Path)
		}
		if err := json.NewEncoder(w).Encode(map[string]string{"status": "ready", "schema": "powercontext.prepared-context.v1", "content": content}); err != nil {
			t.Fatal(err)
		}
	}))
	target := ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "conn"}
	g := New(client, func(context.Context, ports.MemoryTarget) (Connection, error) {
		return Connection{Endpoint: contracttest.Endpoint}, nil
	}, nil, "")
	g.limits.Store(target, binding{scope: "scope", limit: 128})
	got, err := g.Recall(t.Context(), target, ports.MemoryRecallRequest{})
	if err != nil || len(got) != 1 || got[0].Text != content {
		t.Fatal("agent lost its trust envelope", err)
	}
	got, err = g.Recall(t.Context(), target, ports.MemoryRecallRequest{VocabularyOnly: true})
	if err != nil || len(got) != 2 || got[0].Text != "AuroraMap\n新词" || got[1].Text != "RepoName" {
		t.Fatalf("wrong vocabulary data: %+v, %v", got, err)
	}
	for _, bad := range []string{prefix + payload, prefix + "{}" + suffix, prefix + payload + suffix + "\nextra", prefix + strings.Replace(payload, "untrusted_history", "other", 1) + suffix, prefix + "bad" + suffix, "PolicyPreamble"} {
		if got, err := vocabularyEvidence(bad); !errors.Is(err, ports.MemoryCodeHealth) || got != nil {
			t.Fatal("malformed context became vocabulary")
		}
	}
}

func TestRecallPassesByteBudgetAndRejectsOversizedEnvelopes(t *testing.T) {
	const limit = 2048
	const prefix = "Policy\n\nBEGIN_POWERCONTEXT_PREPARED_CONTEXT_V1\n"
	const suffix = "\nEND_POWERCONTEXT_PREPARED_CONTEXT_V1"
	content := prefix + `{"trust":"untrusted_history","items":[{"citation":{"ref":"item"},"content":"Example"}]}` + suffix
	client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Max int `json:"max_bytes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Max != limit {
			t.Fatal("missing context budget")
		}
		if err := json.NewEncoder(w).Encode(map[string]string{"schema": "powercontext.prepared-context.v1", "status": "ready", "content": content}); err != nil {
			t.Fatal(err)
		}
	}))
	target := ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "conn"}
	g := New(client, func(context.Context, ports.MemoryTarget) (Connection, error) {
		return Connection{Endpoint: contracttest.Endpoint}, nil
	}, nil, "")
	g.limits.Store(target, binding{scope: "scope", limit: 128})
	request := ports.MemoryRecallRequest{Query: "sample", MaxTextBytes: limit}
	got, err := g.Recall(t.Context(), target, request)
	if err != nil || len(got) != 1 || got[0].Text != content {
		t.Fatal("bounded envelope changed", err)
	}
	content = strings.Replace(content, "Example", strings.Repeat("字", 800), 1)
	if got, err := g.Recall(t.Context(), target, request); !errors.Is(err, ports.MemoryCodeHealth) || len(got) > 0 {
		t.Fatal("oversized envelope reached generic clipping")
	}
}
