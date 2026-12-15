package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

type mcpSearchStore struct {
	ports.EvidenceStore
	records []domain.Evidence
	called  bool
}

func (s *mcpSearchStore) Search(context.Context, ports.MemorySearch) ([]domain.Evidence, error) {
	s.called = true
	return append([]domain.Evidence(nil), s.records...), nil
}

func TestMCPSearchRefusesWhenOffAndRedacts(t *testing.T) {
	ctx := context.Background()
	secret := "bearer sk-abcdefghijklmnopqrstuvwxyz"
	day := time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC)
	store := &mcpSearchStore{records: []domain.Evidence{
		{SourceKind: domain.EvidenceSelection, SourceID: "old", CapturedAt: day, Text: "older " + secret},
		{SourceKind: domain.EvidenceDictation, SourceID: "new", CapturedAt: day.Add(time.Hour), Text: strings.Repeat("字", 3000)},
	}}
	prefs := MemoryPreferences{}
	if _, err := SearchEvidence(ctx, prefs, store, MCPQuery{Query: "older"}); !errors.Is(err, ErrPortalOff) || store.called {
		t.Fatalf("portal off: %v called %v", err, store.called)
	}
	prefs.Enabled = true
	got, err := SearchEvidence(ctx, prefs, store, MCPQuery{Query: "older"})
	if err != nil || len(got) != 2 || got[0].SourceID != "new" || len(got[0].Text) > MCPTextBytes {
		t.Fatalf("search = %#v, %v", got, err)
	}
	if strings.Contains(got[1].Text, "sk-") || !strings.Contains(got[1].Text, "[redacted:") {
		t.Fatalf("secret leaked: %q", got[1].Text)
	}
	if _, err := SearchEvidence(ctx, prefs, store, MCPQuery{}); !errors.Is(err, ErrMCPRequest) {
		t.Fatalf("empty query: %v", err)
	}
}

func TestMCPSearchCapsResults(t *testing.T) {
	records := make([]domain.Evidence, MCPResultLimit+5)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range records {
		records[i] = domain.Evidence{SourceKind: domain.EvidenceClipboard, SourceID: strings.Repeat("a", i+1), CapturedAt: base.Add(time.Duration(i) * time.Second), Text: "term"}
	}
	store := &mcpSearchStore{records: records}
	got, err := SearchEvidence(context.Background(), MemoryPreferences{Enabled: true}, store, MCPQuery{Query: "term"})
	if err != nil || len(got) != MCPResultLimit || got[0].CapturedAt.Before(got[len(got)-1].CapturedAt) {
		t.Fatalf("limit = %d, %v", len(got), err)
	}
}

func TestMCPRecallRedactsAndSurfacesTotalFailure(t *testing.T) {
	ctx := context.Background()
	prefs := MemoryPreferences{Enabled: true}
	target := MemoryDestination{Target: ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "conn"}}
	gateway := &memoryTestGateway{recall: func(context.Context, ports.MemoryTarget, ports.MemoryRecallRequest) ([]domain.Evidence, error) {
		return []domain.Evidence{{SourceKind: domain.EvidenceAgents, SourceID: "r", CapturedAt: time.Now(), Text: "see bearer sk-abcdefghijklmnopqrstuvwxyz"}}, nil
	}}
	got, err := RecallEvidence(ctx, prefs, gateway, []MemoryDestination{target}, MCPQuery{Query: "see"})
	if err != nil || len(got) != 1 || strings.Contains(got[0].Text, "sk-") {
		t.Fatalf("recall = %#v, %v", got, err)
	}
	gateway.recall = func(context.Context, ports.MemoryTarget, ports.MemoryRecallRequest) ([]domain.Evidence, error) {
		return nil, ports.MemoryCodeUnreachable
	}
	if _, err := RecallEvidence(ctx, prefs, gateway, []MemoryDestination{target}, MCPQuery{Query: "see"}); !errors.Is(err, ports.MemoryCodeUnreachable) {
		t.Fatalf("failure hidden: %v", err)
	}
	if got, err := RecallEvidence(ctx, MemoryPreferences{}, gateway, []MemoryDestination{target}, MCPQuery{Query: "see"}); got != nil || !errors.Is(err, ErrPortalOff) {
		t.Fatalf("portal off recall = %#v, %v", got, err)
	}
}
