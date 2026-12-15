package application

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

func TestSceneMPTA10BackgroundScopedTTLAndCorrection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	scope := ports.MemoryScope{AppID: "editor", Host: "example.org", Repository: "repo"}
	started := make(chan ports.MemoryScope, 1)
	release := make(chan struct{})
	store := memoryTermTestStore{read: func(ctx context.Context, scope ports.MemoryScope) ([]domain.Evidence, error) {
		started <- scope
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return []domain.Evidence{{Text: "LocalAPI"}}, nil
		}
	}}
	gateway := &memoryTestGateway{recall: func(_ context.Context, _ ports.MemoryTarget, request ports.MemoryRecallRequest) ([]domain.Evidence, error) {
		if request.Scope != scope {
			return nil, fmt.Errorf("wrong_scope")
		}
		return []domain.Evidence{{Text: "RemoteAPI\nauthorization: bearer SomeSecretAPI"}}, nil
	}}
	clock := &memoryTestClock{now: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)}
	cache := NewSceneTermCache(store, gateway, clock)
	prefs := MemoryPreferences{Enabled: true, SceneHotwords: true}
	deadline, _ := ctx.Deadline()
	query := MemoryTermQuery{
		Recall: ports.MemoryRecallRequest{Scope: scope, Deadline: deadline},
		Destinations: []MemoryDestination{{
			Target: ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "conn"},
			Policy: domain.MemoryTargetPolicy{Endpoint: "http://localhost:3000"},
		}},
	}
	waitRefresh := func(result <-chan error) {
		t.Helper()
		select {
		case err := <-result:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	result := cache.Refresh(ctx, prefs, query)
	select {
	case got := <-started:
		if got != scope {
			t.Fatalf("store received wrong scope: %v", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	approved := []domain.MemoryEntry{{To: "Approved", Hotword: true, Origin: domain.OriginUser}}
	if got := cache.Snapshot(prefs, scope, approved); !slices.Equal(got, []string{"Approved"}) {
		t.Fatalf("pending refresh changed the snapshot: %v", got)
	}
	close(release)
	waitRefresh(result)
	if got := cache.Snapshot(prefs, scope, approved); !slices.Equal(got, []string{"Approved", "LocalAPI", "RemoteAPI"}) {
		t.Fatalf("unexpected scoped snapshot: %v", got)
	}
	if got := cache.Lookup(prefs, ports.MemoryScope{AppID: "editor", Repository: "other"}); len(got) != 0 {
		t.Fatalf("terms leaked into another scope: %v", got)
	}
	if got := cache.Lookup(MemoryPreferences{Enabled: true}, scope); len(got) != 0 {
		t.Fatalf("scene terms appeared with the feature off: %v", got)
	}
	if got := NewSceneTermCache(store, gateway, clock).Lookup(prefs, scope); len(got) != 0 {
		t.Fatalf("scene terms survived cache recreation: %v", got)
	}
	if err := cache.CorrectAway(scope, "LocalAPI"); err != nil {
		t.Fatal(err)
	}
	if got := cache.Lookup(prefs, scope); !slices.Equal(got, []string{"RemoteAPI"}) {
		t.Fatalf("corrected-away term was still eligible: %v", got)
	}
	clock.now = clock.now.Add(10 * time.Minute)
	if got := cache.Lookup(prefs, scope); len(got) != 0 {
		t.Fatalf("expired scene terms: %v", got)
	}
	waitRefresh(cache.Refresh(ctx, prefs, query))
	<-started
	if got := cache.Lookup(prefs, scope); !slices.Equal(got, []string{"RemoteAPI"}) {
		t.Fatalf("refresh lost the correction: %v", got)
	}
	clock.now = clock.now.Add(7*24*time.Hour - 10*time.Minute)
	waitRefresh(cache.Refresh(ctx, prefs, query))
	if got := cache.Lookup(prefs, scope); !slices.Equal(got, []string{"LocalAPI", "RemoteAPI"}) {
		t.Fatalf("correction did not expire: %v", got)
	}
}

func TestSceneMPTA10RespectsSnapshotBudgets(t *testing.T) {
	scope := ports.MemoryScope{AppID: "editor"}
	const shortTerms = 20
	terms := make([]string, shortTerms)
	for i := range terms {
		terms[i] = fmt.Sprintf("API%02d", i)
	}
	store := memoryTermTestStore{read: func(context.Context, ports.MemoryScope) ([]domain.Evidence, error) {
		return []domain.Evidence{{Text: strings.Join(terms, " ")}}, nil
	}}
	prefs := MemoryPreferences{Enabled: true, SceneHotwords: true}
	clock := &memoryTestClock{now: time.Now()}
	cache := NewSceneTermCache(store, nil, clock)
	query := MemoryTermQuery{Recall: ports.MemoryRecallRequest{Scope: scope}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := <-cache.Refresh(ctx, prefs, query); err != nil {
		t.Fatal(err)
	}
	if got := cache.Snapshot(prefs, scope, nil); len(got) != 16 {
		t.Fatalf("scene snapshot contains %d terms, want 16", len(got))
	}
	approved := make([]domain.MemoryEntry, domain.MaxASRHotwords-1)
	for i := range approved {
		approved[i] = domain.MemoryEntry{To: fmt.Sprintf("Approved%02d", i), Hotword: true, Origin: domain.OriginUser}
	}
	got := cache.Snapshot(prefs, scope, approved)
	if len(got) != domain.MaxASRHotwords || !slices.Equal(got[:len(approved)], domain.ASRHotwords(approved)) {
		t.Fatalf("scene terms displaced approved terms: %v", got)
	}
	clock.now = clock.now.Add(10 * time.Minute)
	for i := range terms {
		terms[i] = fmt.Sprintf("API%02d%s", i, strings.Repeat("x", 59))
	}
	if err := <-cache.Refresh(ctx, prefs, query); err != nil {
		t.Fatal(err)
	}
	got = cache.Snapshot(prefs, scope, nil)
	if len(got) != 7 || len([]rune(strings.Join(got, " "))) > 512 {
		t.Fatalf("scene terms exceeded the code-point budget: %v", got)
	}
}
