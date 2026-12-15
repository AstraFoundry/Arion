package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

type memoryTestGateway struct {
	ports.MemoryGateway
	healthErr error
	batchErr  error
	health    int
	limit     int
	batches   [][]string
	captured  map[string]bool
	recall    func(context.Context, ports.MemoryTarget, ports.MemoryRecallRequest) ([]domain.Evidence, error)
}

func (g *memoryTestGateway) Health(context.Context, ports.MemoryTarget) error {
	g.health++
	return g.healthErr
}

func (g *memoryTestGateway) Capabilities(context.Context, ports.MemoryTarget) (ports.MemoryGatewayCapabilities, error) {
	return ports.MemoryGatewayCapabilities{MaxCaptureBatch: g.limit}, nil
}

func (g *memoryTestGateway) Capture(_ context.Context, _ ports.MemoryTarget, batch []domain.Evidence) error {
	var ids []string
	for _, row := range batch {
		ids = append(ids, row.SourceID)
		g.captured[row.SourceID] = true
	}
	g.batches = append(g.batches, ids)
	return g.batchErr
}

func (g *memoryTestGateway) Recall(ctx context.Context, target ports.MemoryTarget, request ports.MemoryRecallRequest) ([]domain.Evidence, error) {
	return g.recall(ctx, target, request)
}

type deliveryTestStore struct {
	ports.EvidenceStore
	rows  []ports.MemoryOutboxEntry
	query ports.MemoryOutboxQuery
}

func (s *deliveryTestStore) Due(_ context.Context, query ports.MemoryOutboxQuery) ([]ports.MemoryOutboxEntry, error) {
	s.query = query
	var due []ports.MemoryOutboxEntry
	for _, row := range s.rows {
		if !row.Attempt.Delivered && !row.Attempt.RetryAt.After(query.DueAt) &&
			slices.Contains(query.Sources, row.Evidence.SourceKind) {
			due = append(due, row)
		}
		if len(due) == query.Limit {
			break
		}
	}
	return due, nil
}

func (s *deliveryTestStore) RecordAttempt(_ context.Context, target ports.MemoryTarget, attempts map[string]ports.MemoryAttempt) error {
	if target != s.query.Target {
		return errors.New("wrong_target")
	}
	for i, row := range s.rows {
		if attempt, ok := attempts[row.Evidence.SourceID]; ok {
			s.rows[i].Attempt = attempt
		}
	}
	return nil
}

func TestDeliveryMPTA01MPTA07ConnectionAndConsent(t *testing.T) {
	ctx := context.Background()
	gateway := &memoryTestGateway{healthErr: errors.New("unexpected_health_error")}
	destination := MemoryDestination{
		Target: ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "conn"},
		Policy: domain.MemoryTargetPolicy{Endpoint: "https://memory.example"},
	}
	if _, err := CheckMemoryDestination(ctx, gateway, destination); !errors.Is(err, ports.MemoryCodeRemote) || gateway.health != 0 {
		t.Fatalf("unconfirmed remote connection returned %v", err)
	}
	destination.Policy.Endpoint = "invalid"
	if _, err := CheckMemoryDestination(ctx, gateway, destination); !errors.Is(err, ports.MemoryCodeAddress) {
		t.Fatalf("invalid endpoint returned %v", err)
	}
	destination.Policy.Endpoint = "https://memory.example"
	destination.Policy.RemoteConfirmed = true
	if _, err := CheckMemoryDestination(ctx, gateway, destination); !errors.Is(err, ports.MemoryCodeHealth) || gateway.health != 1 {
		t.Fatalf("failed health check returned %v", err)
	}
	gateway.healthErr = nil
	if _, err := CheckMemoryDestination(ctx, gateway, destination); err != nil || gateway.health != 2 {
		t.Fatalf("healthy connection returned %v", err)
	}
	store := &deliveryTestStore{}
	service := NewDeliveryService(store, gateway, &memoryTestClock{})
	prefs := MemoryPreferences{Enabled: true, Sources: []MemorySource{MemorySourceSelection}}
	if n, err := service.Deliver(ctx, prefs, destination); n != 0 || err != nil || store.query.Limit != 0 {
		t.Fatalf("new connection attempted delivery: %d, %v", n, err)
	}
	prefs.Enabled = false
	destination.Policy.AllowedSources = []domain.EvidenceSourceKind{domain.EvidenceSelection}
	if n, err := service.Deliver(ctx, prefs, destination); n != 0 || err != nil || store.query.Limit != 0 {
		t.Fatalf("disabled portal attempted delivery: %d, %v", n, err)
	}
}

func TestDeliveryMPTA08RetriesAndBatchesBothTargets(t *testing.T) {
	ctx := context.Background()
	for _, kind := range []domain.MemoryOutboundTarget{domain.MemoryTargetPowerContext, domain.MemoryTargetNowledge} {
		t.Run(string(kind), func(t *testing.T) {
			clock := &memoryTestClock{now: time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)}
			store := &deliveryTestStore{}
			for i := range 130 {
				records, err := domain.PrepareEvidence(domain.Evidence{
					SourceKind: domain.EvidenceSelection, Text: fmt.Sprintf("event %d", i), CapturedAt: clock.now,
				})
				if err != nil {
					t.Fatal(err)
				}
				store.rows = append(store.rows, ports.MemoryOutboxEntry{Evidence: records[0]})
			}
			gateway := &memoryTestGateway{captured: make(map[string]bool)}
			service := NewDeliveryService(store, gateway, clock)
			prefs := MemoryPreferences{Enabled: true, Sources: []MemorySource{MemorySourceSelection}}
			destination := MemoryDestination{
				Target: ports.MemoryTarget{Kind: kind, ID: "conn"},
				Policy: domain.MemoryTargetPolicy{Endpoint: "http://localhost:3000", AllowedSources: []domain.EvidenceSourceKind{domain.EvidenceSelection}},
			}
			for i, code := range []ports.MemoryFailureCode{ports.MemoryCodeUnreachable, ports.MemoryCodeRejected, ports.MemoryCodePayloadRejected} {
				gateway.batchErr = fmt.Errorf("lost capture response: %w", code)
				if _, err := service.Deliver(ctx, prefs, destination); !errors.Is(err, code) {
					t.Fatalf("delivery returned %v, want %v", err, code)
				}
				attempt := store.rows[0].Attempt
				if attempt.Failures != i+1 || attempt.Failure != code || attempt.RetryAt.Sub(clock.now) != time.Second<<i {
					t.Fatalf("invalid retry state %+v", attempt)
				}
				// The first batch's IDs survive an ambiguous response and retry.
				if !slices.Equal(gateway.batches[0], gateway.batches[i]) || len(gateway.batches[i]) != 128 {
					t.Fatal("unexpected batch size or retry IDs")
				}
				clock.now = attempt.RetryAt
			}
			store.rows[0].Attempt.Failures = 30
			if _, err := service.Deliver(ctx, prefs, destination); !errors.Is(err, ports.MemoryCodePayloadRejected) ||
				store.rows[0].Attempt.RetryAt.Sub(clock.now) != time.Hour {
				t.Fatalf("invalid capped retry: %v", err)
			}
			gateway.batchErr = nil
			// The two records outside the failed batches are still due.
			if n, err := service.Deliver(ctx, prefs, destination); n != 2 || err != nil {
				t.Fatalf("batch during backoff returned %d, %v", n, err)
			}
			clock.now = clock.now.Add(time.Hour)
			gateway.limit = 100
			for _, want := range []int{100, 28, 0} {
				if n, err := service.Deliver(ctx, prefs, destination); n != want || err != nil {
					t.Fatalf("delivery returned %d, %v, want %d", n, err, want)
				}
			}
			if len(gateway.captured) != 130 {
				t.Fatal("missing evidence or unstable idempotency keys")
			}
		})
	}
}

func TestAcceptedJobRemainsDueUntilConfirmed(t *testing.T) {
	clock := &memoryTestClock{now: time.Unix(100, 0)}
	store := &deliveryTestStore{}
	for _, id := range []string{"first", "second"} {
		store.rows = append(store.rows, ports.MemoryOutboxEntry{Evidence: domain.Evidence{SourceID: id, Text: "Example", CapturedAt: clock.now, SourceKind: domain.EvidenceSelection}})
	}
	gateway := &memoryTestGateway{limit: 1, captured: map[string]bool{}, batchErr: ports.ErrMemoryPending}
	service := NewDeliveryService(store, gateway, clock)
	dest := MemoryDestination{
		Target: ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "conn"},
		Policy: domain.MemoryTargetPolicy{Endpoint: "http://localhost:3000", AllowedSources: []domain.EvidenceSourceKind{domain.EvidenceSelection}},
	}
	run := func(want int) {
		t.Helper()
		n, err := service.Deliver(t.Context(), MemoryPreferences{Enabled: true, Sources: []MemorySource{MemorySourceSelection}}, dest)
		if n != want || err != nil {
			t.Fatalf("delivery = %d, %v", n, err)
		}
	}
	run(0)
	state := store.rows[0].Attempt
	if state.Delivered || state.Failure != "" || state.Failures != 0 || !state.RetryAt.After(clock.now) {
		t.Fatalf("pending attempt = %+v", state)
	}
	gateway.batchErr = nil
	run(1)
	run(0)
	clock.now = state.RetryAt
	run(1)
	if len(gateway.batches) != 3 || gateway.batches[1][0] != "second" || !store.rows[0].Attempt.Delivered {
		t.Fatal("verification delayed unrelated delivery or failed to settle")
	}
}
