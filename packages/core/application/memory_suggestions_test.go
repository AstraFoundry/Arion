package application

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

type memoryTermReader func(context.Context, ports.MemoryScope) ([]domain.Evidence, error)

type memoryTermTestStore struct {
	ports.EvidenceStore
	read memoryTermReader
}

func (s memoryTermTestStore) TermStatistics(ctx context.Context, scope ports.MemoryScope) ([]domain.Evidence, error) {
	return s.read(ctx, scope)
}

type suppressionTestStore map[string]bool

func (s suppressionTestStore) Suppressed(context.Context) ([]string, error) {
	var terms []string
	for term := range s {
		terms = append(terms, term)
	}
	return terms, nil
}

func (s suppressionTestStore) Suppress(_ context.Context, term string) error {
	s[term] = true
	return nil
}

func TestSuggestionsMPTA09EvidenceRecallApprovalAndDismissal(t *testing.T) {
	ctx := context.Background()
	firstDay := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	secondDay := firstDay.AddDate(0, 0, 1)
	scope := ports.MemoryScope{AppID: "editor", Repository: "repo"}
	local := []domain.Evidence{
		{SourceKind: domain.EvidenceDictation, SourceID: "one", CapturedAt: firstDay, Text: "ArionCore OneDayAPI"},
		{SourceKind: domain.EvidenceDictation, SourceID: "two", CapturedAt: firstDay, Text: "ArionCore OneDayAPI"},
		{SourceKind: domain.EvidenceDictation, SourceID: "four", CapturedAt: firstDay, Text: "OneDayAPI"},
	}
	store := memoryTermTestStore{read: func(_ context.Context, requested ports.MemoryScope) ([]domain.Evidence, error) {
		if requested != scope {
			t.Fatalf("wrong local scope: %v", requested)
		}
		return local, nil
	}}
	deadline := time.Now().Add(time.Minute)
	gateway := &memoryTestGateway{recall: func(ctx context.Context, target ports.MemoryTarget, request ports.MemoryRecallRequest) ([]domain.Evidence, error) {
		if actual, ok := ctx.Deadline(); !ok || !actual.Equal(deadline) || request.Scope != scope || !request.VocabularyOnly || request.Query != "repo" || target.ID != "conn" {
			t.Fatal("recall lost its deadline, scope, query or target")
		}
		return []domain.Evidence{{SourceKind: domain.EvidenceSelection, SourceID: "three", CapturedAt: secondDay, Text: "ArionCore"}}, nil
	}}
	query := MemoryTermQuery{
		Recall: ports.MemoryRecallRequest{Scope: scope, Query: "repo", Deadline: deadline},
	}
	prefs := MemoryPreferences{Enabled: true}
	suppression := make(suppressionTestStore)
	var vocabulary []domain.MemoryEntry
	service := NewSuggestionService(store, suppression, gateway, nil, func(_ context.Context, term string, origin HotwordProvenance) error {
		if origin != HotwordFromMemory {
			t.Fatalf("wrong provenance %q", origin)
		}
		vocabulary = append(vocabulary, domain.MemoryEntry{To: term, Hotword: true, Origin: domain.OriginUser})
		return nil
	})
	if got, err := service.Compute(ctx, prefs, query, nil); len(got) != 0 || err != nil {
		t.Fatalf("insufficient evidence produced %v, %v", got, err)
	}
	query.Destinations = []MemoryDestination{{
		Target: ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "conn"},
		Policy: domain.MemoryTargetPolicy{Endpoint: "http://localhost:3000"},
	}}
	got, err := service.Compute(ctx, prefs, query, nil)
	if err != nil || len(got) != 1 || got[0].Term != "ArionCore" || got[0].Count != 3 ||
		!slices.Equal(got[0].Sources, []domain.EvidenceSourceKind{domain.EvidenceDictation, domain.EvidenceSelection}) {
		t.Fatalf("unexpected suggestions %v, %v", got, err)
	}
	if words := domain.ASRHotwords(vocabulary); len(words) != 0 {
		t.Fatal("a suggestion changed approved recognition vocabulary")
	}
	if err := service.Accept(ctx, got[0].Term); err != nil {
		t.Fatal(err)
	}
	approved := domain.ASRHotwords(vocabulary)
	if !slices.Equal(approved, []string{"ArionCore"}) {
		t.Fatalf("unexpected approved hotwords %v", approved)
	}
	if got, err := service.Compute(ctx, prefs, query, approved); len(got) != 0 || err != nil {
		t.Fatalf("approved term was suggested: %v, %v", got, err)
	}
	if err := service.Dismiss(ctx, "ArionCore"); err != nil {
		t.Fatal(err)
	}
	restarted := NewSuggestionService(store, suppression, gateway, nil, nil)
	if got, err := restarted.Compute(ctx, prefs, query, nil); len(got) != 0 || err != nil {
		t.Fatalf("dismissed term was suggested after restart: %v, %v", got, err)
	}
}

func TestSuggestionsMPTA06MPTA09NormalizationAndFallback(t *testing.T) {
	ctx := context.Background()
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	records := []domain.Evidence{
		{SourceKind: domain.EvidenceSelection, SourceID: "one", CapturedAt: day, Text: "ArionCore Arion-CORE FallbackAPI"},
		{SourceKind: domain.EvidenceSelection, SourceID: "two", CapturedAt: day, Text: "ArionCore FallbackAPI"},
		{SourceKind: domain.EvidenceSelection, SourceID: "three", CapturedAt: day.AddDate(0, 0, 1), Text: "Arion-CORE FallbackAPI"},
	}
	store := memoryTermTestStore{read: func(context.Context, ports.MemoryScope) ([]domain.Evidence, error) { return records, nil }}
	var inferenceErr error
	router := NewPortalInferenceRouter(portalInferenceFunc(func(_ context.Context, task ports.TermNormalization) ([]string, error) {
		if !slices.Equal(task.Terms, []string{"Arion-CORE", "ArionCore", "FallbackAPI"}) {
			t.Fatalf("unexpected deterministic terms %v", task.Terms)
		}
		return []string{"ArionCore", "ArionCore", "<|invalid|>"}, inferenceErr
	}))
	prefs := MemoryPreferences{Enabled: true}
	service := NewSuggestionService(store, make(suppressionTestStore), nil, router, nil)
	got, err := service.Compute(ctx, prefs, MemoryTermQuery{}, nil)
	if err != nil || len(got) != 2 || got[0].Term != "ArionCore" || got[0].Count != 3 || got[1].Term != "FallbackAPI" {
		t.Fatalf("unexpected normalized suggestions %v, %v", got, err)
	}
	inferenceErr = errors.New("MODEL_UNAVAILABLE")
	got, err = service.Compute(ctx, prefs, MemoryTermQuery{}, nil)
	if !errors.Is(err, inferenceErr) || len(got) != 1 || got[0].Term != "FallbackAPI" {
		t.Fatalf("unexpected deterministic fallback %v, %v", got, err)
	}
}

func TestRecallTermsRetainsHealthyTargetOnTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gateway := &memoryTestGateway{recall: func(ctx context.Context, target ports.MemoryTarget, _ ports.MemoryRecallRequest) ([]domain.Evidence, error) {
			if target.Kind == domain.MemoryTargetPowerContext {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return []domain.Evidence{{Text: "ExampleAPI"}}, nil
		}}
		query := MemoryTermQuery{Recall: ports.MemoryRecallRequest{Deadline: time.Now().Add(time.Second)}}
		for _, kind := range []domain.MemoryOutboundTarget{domain.MemoryTargetPowerContext, domain.MemoryTargetNowledge} {
			query.Destinations = append(query.Destinations, MemoryDestination{Target: ports.MemoryTarget{Kind: kind, ID: string(kind)}, Policy: domain.MemoryTargetPolicy{Endpoint: "http://localhost:3000"}})
		}
		records, err := recallMemoryTerms(t.Context(), gateway, query)
		if !errors.Is(err, context.DeadlineExceeded) || len(records) != 1 || records[0].Text != "ExampleAPI" {
			t.Fatalf("partial recall = %v, %v", records, err)
		}
	})
}
