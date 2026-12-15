package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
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

type stalledGateway struct{ *memoryTestGateway }

func (g stalledGateway) Health(ctx context.Context, _ ports.MemoryTarget) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestMCPRecallReturnsHealthyTargetAndCancelsStalledPeer(t *testing.T) {
	for _, slow := range []string{"one", "two"} {
		synctest.Test(t, func(t *testing.T) {
			cancelled := make(chan struct{})
			gate := &memoryTestGateway{recall: func(ctx context.Context, target ports.MemoryTarget, request ports.MemoryRecallRequest) ([]domain.Evidence, error) {
				if request.MaxTextBytes != MCPTextBytes || request.Deadline.IsZero() {
					t.Error("missing response bounds")
				}
				if target.ID == slow {
					<-ctx.Done()
					close(cancelled)
					return nil, ctx.Err()
				}
				return []domain.Evidence{{Text: "Healthy"}}, nil
			}}
			targets := []MemoryDestination{{Target: ports.MemoryTarget{ID: "one"}}, {Target: ports.MemoryTarget{ID: "two"}}}
			start := time.Now()
			got, err := RecallEvidence(t.Context(), MemoryPreferences{Enabled: true}, stalledGateway{gate}, targets, MCPQuery{Query: "test"})
			if err != nil || len(got) != 1 || got[0].Text != "Healthy" || time.Since(start) != mcpProbeAfter+mcpProbeBudget {
				t.Fatalf("result %v, %v in %s", got, err, time.Since(start))
			}
			<-cancelled
		})
	}
}

func TestMCPRecallWaitsPastEmptyResultAndReservesSocketTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		targets := []MemoryDestination{{Target: ports.MemoryTarget{ID: "one"}}, {Target: ports.MemoryTarget{ID: "two"}}}
		gate := &memoryTestGateway{recall: func(ctx context.Context, target ports.MemoryTarget, _ ports.MemoryRecallRequest) ([]domain.Evidence, error) {
			if target.ID == "one" {
				return nil, nil
			}
			select {
			case <-time.After(time.Second):
				return []domain.Evidence{{Text: "Second"}}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}}
		got, err := RecallEvidence(t.Context(), MemoryPreferences{Enabled: true}, gate, targets, MCPQuery{Query: "test"})
		if err != nil || len(got) != 1 || got[0].Text != "Second" {
			t.Fatalf("premature empty recall: %v %v", got, err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, err = RecallEvidence(ctx, MemoryPreferences{Enabled: true}, gate, targets, MCPQuery{Query: "test", Target: "two"})
		if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			t.Fatalf("did not reserve response time: %v, %v", err, ctx.Err())
		}
	})
}

func TestMCPRecallIncludesSlowHealthyPeerUnderResultLimit(t *testing.T) {
	for _, slow := range []string{"one", "two"} {
		synctest.Test(t, func(t *testing.T) {
			gate := &memoryTestGateway{recall: func(ctx context.Context, target ports.MemoryTarget, _ ports.MemoryRecallRequest) ([]domain.Evidence, error) {
				if target.ID == slow {
					select {
					case <-time.After(3 * time.Second):
						return []domain.Evidence{{Text: "Exclusive"}}, nil
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				items := make([]domain.Evidence, MCPResultLimit+1)
				for i := range items {
					items[i] = domain.Evidence{Text: "Common", CapturedAt: time.Now()}
				}
				return items, nil
			}}
			targets := []MemoryDestination{{Target: ports.MemoryTarget{ID: "one"}}, {Target: ports.MemoryTarget{ID: "two"}}}
			got, err := RecallEvidence(t.Context(), MemoryPreferences{Enabled: true}, gate, targets, MCPQuery{Query: "test"})
			if err != nil || len(got) != MCPResultLimit || got[len(got)-1].Text != "Exclusive" {
				t.Fatalf("missing slow peer: %v, %v", got, err)
			}
		})
	}
}

func TestMCPRecallUsesShortClientBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := &memoryTestGateway{recall: func(ctx context.Context, target ports.MemoryTarget, _ ports.MemoryRecallRequest) ([]domain.Evidence, error) {
			if target.ID == "slow" {
				select {
				case <-time.After(1900 * time.Millisecond):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return []domain.Evidence{{Text: target.ID}}, nil
		}}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		targets := []MemoryDestination{{Target: ports.MemoryTarget{ID: "fast"}}, {Target: ports.MemoryTarget{ID: "slow"}}}
		got, err := RecallEvidence(ctx, MemoryPreferences{Enabled: true}, gate, targets, MCPQuery{Query: "test"})
		if err != nil || len(got) != 2 || gate.health != 0 {
			t.Fatalf("short budget: %v %v, probes %d", got, err, gate.health)
		}
	})
}
