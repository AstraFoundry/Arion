package nowledge

import (
	"context"
	"crypto/sha256"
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

func (s fixtureThreads) BeginSource(_ context.Context, t ports.MemoryTarget, id string) (string, bool, bool, error) {
	k := threadKey{t, id}
	remote, retry := s[k]
	s[k] = remote
	return remote, retry, s[threadKey{t, "queued-" + id}] != "", nil
}

func (s fixtureThreads) SaveSource(_ context.Context, t ports.MemoryTarget, id, remote string, queued bool) error {
	s[threadKey{t, id}] = remote
	if queued {
		s[threadKey{t, "queued-" + id}] = remote
	}
	return nil
}

func TestDocumentedContracts(t *testing.T) {
	var creates, appends, ingests, extracts atomic.Int32
	client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer placeholder-key" {
			t.Error("missing gateway authorization")
		}
		var body map[string]any
		if r.Method == http.MethodPost && !strings.HasSuffix(r.URL.Path, "/extract") && json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid JSON request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /health":
			fmt.Fprint(w, `{"status":"healthy","version":"fixture","database_connected":true,"services_ready":true}`)
		case "POST /sources/ingest/content":
			if body["name"] != fmt.Sprintf("arion-%x.md", sha256.Sum256([]byte("placeholder-source"))) || body["content"] != "Placeholder evidence" || body["space_id"] != "test-space" {
				t.Error("invalid evidence ingestion")
			}
			ingests.Add(1)
			fmt.Fprintf(w, `{"source_id":"server-source","original_name":%q,"is_duplicate":false}`, body["name"])
		case "GET /sources/server-source":
			if r.URL.Query().Get("space_id") != "test-space" {
				t.Error("lost receipt space")
			}
			fmt.Fprintf(w, `{"source":{"id":"server-source","space_id":"test-space","original_name":"arion-%x.md","sha256":"%x","lifecycle_state":"extracted"}}`, sha256.Sum256([]byte("placeholder-source")), sha256.Sum256([]byte("Placeholder evidence")))
		case "POST /sources/server-source/extract":
			if r.URL.Query().Get("space_id") != "test-space" {
				t.Error("lost space")
			}
			extracts.Add(1)
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"status":"queued","source_id":"server-source"}`)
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
	for attempt := range 2 {
		for _, record := range []domain.Evidence{selection, turn} {
			var want error
			if attempt == 0 && record.SourceID == selection.SourceID {
				want = ports.ErrMemoryPending
			}
			if err := gateway.Capture(ctx, target, []domain.Evidence{record}); !errors.Is(err, want) {
				t.Fatal(err)
			}
		}
		gateway = New(client, resolve, bindings, "test-space")
	}
	if creates.Load() != 1 || appends.Load() != 2 || ingests.Load() != 1 || extracts.Load() != 1 {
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

func testResolve(context.Context, ports.MemoryTarget) (Connection, error) {
	return Connection{Endpoint: contracttest.Endpoint, Token: "placeholder-key"}, nil
}

func TestSummaryNeedsAuthenticatedReadiness(t *testing.T) {
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "target"}
	for _, tc := range []struct {
		summary, details string
		status           int
		want             error
	}{
		{`{"status":"ok"}`, `{"status":"ok","database_connected":true,"services_ready":true}`, 200, nil},
		{`{"status":"ok"}`, `{"status":"ok","database_connected":false,"services_ready":true}`, 200, ports.MemoryCodeHealth},
		{`{"status":"ok"}`, `{}`, 401, ports.MemoryCodeRejected},
		{`{"status":"ok","database_connected":true,"services_ready":false}`, "", 0, ports.MemoryCodeHealth},
		{`{"status":"error","database_connected":true,"services_ready":true}`, "", 0, ports.MemoryCodeHealth},
	} {
		client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				fmt.Fprint(w, tc.summary)
				return
			}
			if tc.status == 0 || r.URL.Path != "/health/details" || r.Header.Get("Authorization") != "Bearer placeholder-key" {
				t.Fatal("unexpected health request")
			}
			w.WriteHeader(tc.status)
			fmt.Fprint(w, tc.details)
		}))
		if err := New(client, testResolve, nil, "").Health(t.Context(), target); !errors.Is(err, tc.want) {
			t.Errorf("health = %v, want %v", err, tc.want)
		}
	}
}

func TestSourceResumesAmbiguousIngestAndFailedExtraction(t *testing.T) {
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "target"}
	record := domain.Evidence{SourceKind: domain.EvidenceDictation, SourceID: "local", Text: "AuroraMap", CapturedAt: time.Unix(1, 0)}
	bindings := fixtureThreads{}
	var ingests, pages, extracts int
	var name string
	client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sources/ingest/content":
			ingests++
			var body struct{ Name string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			name = body.Name
			w.WriteHeader(http.StatusBadGateway)
		case "/sources":
			pages++
			if r.URL.Query().Get("space_id") != "default" {
				t.Fatal("missing space")
			}
			if r.URL.Query().Get("offset") == "0" {
				fmt.Fprint(w, `{"total":2,"sources":[{"space_id":"default","id":"other","original_name":"other.md"}]}`)
				return
			}
			fmt.Fprintf(w, `{"total":2,"sources":[{"space_id":"default","id":"remote","original_name":%q,"sha256":"%x"}]}`, name, sha256.Sum256([]byte(record.Text)))
		case "/sources/remote":
			state := "indexed"
			if extracts >= 3 {
				state = "extracted"
			}
			fmt.Fprintf(w, `{"source":{"id":"remote","space_id":"default","original_name":%q,"sha256":"%x","lifecycle_state":%q}}`, name, sha256.Sum256([]byte(record.Text)), state)
		case "/sources/remote/extract":
			extracts++
			if extracts == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"status":"already_queued","source_id":"remote"}`)
		default:
			t.Fatal(r.URL.Path)
		}
	}))
	for i, want := range []error{ports.MemoryCodeUnreachable, ports.MemoryCodeUnreachable, ports.ErrMemoryPending, ports.ErrMemoryPending, nil} {
		err := New(client, testResolve, bindings, "").Capture(t.Context(), target, []domain.Evidence{record})
		if !errors.Is(err, want) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if ingests != 1 || pages != 2 || extracts != 3 {
		t.Fatalf("ingests=%d pages=%d extracts=%d", ingests, pages, extracts)
	}
}

func TestAmbiguousSourceNeverResendsOnUnverifiedLibraryPage(t *testing.T) {
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "target"}
	record := domain.Evidence{SourceKind: domain.EvidenceDictation, SourceID: "local", Text: "ExampleAPI", CapturedAt: time.Unix(1, 0)}
	name := fmt.Sprintf("arion-%x.md", sha256.Sum256([]byte(record.SourceID)))
	for _, tc := range []struct {
		body string
		want error
	}{
		{`{"total":1,"sources":[]}`, ports.MemoryCodeHealth},
		{`{"sources":[]}`, ports.MemoryCodeHealth},
		{`{"total":0,"sources":null}`, ports.MemoryCodeHealth},
		{`{"total":1,"sources":[{"id":"other","space_id":"unrelated","original_name":"other.md"}]}`, ports.MemoryCodeHealth},
		{fmt.Sprintf(`{"total":1,"sources":[{"id":"existing","space_id":"default","original_name":%q,"sha256":"%x"}]}`, name, sha256.Sum256([]byte("different"))), ports.MemoryCodePayloadRejected},
	} {
		client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/sources" {
				t.Fatal("unexpected write after ambiguous upload")
			}
			fmt.Fprint(w, tc.body)
		}))
		bindings := fixtureThreads{threadKey{target, record.SourceID}: ""}
		err := New(client, testResolve, bindings, "").Capture(t.Context(), target, []domain.Evidence{record})
		if !errors.Is(err, tc.want) {
			t.Errorf("reconciliation = %v, want %v", err, tc.want)
		}
	}
}

func TestQueuedSourceChecksIdentityAndStateBeforeRequeue(t *testing.T) {
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "target"}
	record := domain.Evidence{SourceKind: domain.EvidenceDictation, SourceID: "local", Text: "ExampleAPI", CapturedAt: time.Unix(1, 0)}
	bindings := fixtureThreads{}
	if err := bindings.SaveSource(t.Context(), target, "local", "remote", true); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, space, text, state string
		want                   error
	}{
		{"remote", "default", "ExampleAPI", "extracted", nil},
		{"remote", "default", "ExampleAPI", "extracting", ports.ErrMemoryPending},
		{"remote", "default", "ExampleAPI", "unknown", ports.MemoryCodeHealth},
		{"other", "default", "ExampleAPI", "indexed", ports.MemoryCodeHealth},
		{"remote", "other", "ExampleAPI", "indexed", ports.MemoryCodeHealth},
		{"remote", "default", "changed", "indexed", ports.MemoryCodePayloadRejected},
	} {
		client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/sources/remote" || r.URL.Query().Get("space_id") != "default" {
				t.Fatal("unexpected operation", r.Method, r.URL.Path)
			}
			fmt.Fprintf(w, `{"source":{"id":%q,"space_id":%q,"original_name":"arion-%x.md","sha256":"%x","lifecycle_state":%q}}`, tc.id, tc.space, sha256.Sum256([]byte("local")), sha256.Sum256([]byte(tc.text)), tc.state)
		}))
		if err := New(client, testResolve, bindings, "").Capture(t.Context(), target, []domain.Evidence{record}); !errors.Is(err, tc.want) {
			t.Fatalf("%s: %v, want %v", tc.state, err, tc.want)
		}
	}
}
