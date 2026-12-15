package application

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

const memoryBatchLimit = 128

var errMemoryOutbox = errors.New("invalid_memory_outbox_batch")

type MemoryDestination struct {
	Target ports.MemoryTarget
	Policy domain.MemoryTargetPolicy
}

// CheckMemoryDestination checks consent and gateway health before the caller
// persists a connection. The gateway must use the endpoint in Policy.
func CheckMemoryDestination(ctx context.Context, gateway ports.MemoryGateway, destination MemoryDestination) (ports.MemoryGatewayCapabilities, error) {
	if err := destination.validate(); err != nil {
		return ports.MemoryGatewayCapabilities{}, err
	}
	if err := gateway.Health(ctx, destination.Target); err != nil {
		return ports.MemoryGatewayCapabilities{}, gatewayFailure(ctx, err, ports.MemoryCodeHealth)
	}
	capabilities, err := gateway.Capabilities(ctx, destination.Target)
	if err != nil {
		return ports.MemoryGatewayCapabilities{}, gatewayFailure(ctx, err, ports.MemoryCodeHealth)
	}
	return capabilities, ctx.Err()
}

func (d MemoryDestination) validate() error {
	if d.Target.ID == "" || (d.Target.Kind != domain.MemoryTargetPowerContext && d.Target.Kind != domain.MemoryTargetNowledge) {
		return ports.MemoryCodeAddress
	}
	loopback, err := domain.MemoryEndpointIsLoopback(d.Policy.Endpoint)
	if err != nil {
		return ports.MemoryCodeAddress
	}
	if !loopback && !d.Policy.RemoteConfirmed {
		return ports.MemoryCodeRemote
	}
	return nil
}

type DeliveryService struct {
	store   ports.EvidenceStore
	gateway ports.MemoryGateway
	clock   ports.Clock
	mu      sync.Mutex
	running map[ports.MemoryTarget]bool
}

func NewDeliveryService(store ports.EvidenceStore, gateway ports.MemoryGateway, clock ports.Clock) *DeliveryService {
	return &DeliveryService{store: store, gateway: gateway, clock: clock, running: make(map[ports.MemoryTarget]bool)}
}

// Deliver sends one due batch. Call with the current preferences and
// destination, and cancel ctx when either permission or connection changes.
// A concurrent call for the same connection leaves delivery to its owner.
func (s *DeliveryService) Deliver(ctx context.Context, prefs MemoryPreferences, destination MemoryDestination) (int, error) {
	if !prefs.Enabled {
		return 0, nil
	}
	if err := destination.validate(); err != nil {
		return 0, err
	}
	policy := domain.MemoryOutboundPolicy{PowerContext: destination.Policy, Nowledge: destination.Policy}
	var sources []domain.EvidenceSourceKind
	for _, source := range MemorySources {
		kind := domain.EvidenceSourceKind(source)
		allowed, err := policy.Allows(destination.Target.Kind, kind)
		if err != nil {
			return 0, err
		}
		if allowed && prefs.SourceOn(source) {
			sources = append(sources, kind)
		}
	}
	if len(sources) == 0 || !s.begin(destination.Target) {
		return 0, nil
	}
	defer s.end(destination.Target)
	return s.deliverDue(ctx, ports.MemoryOutboxQuery{
		Target: destination.Target, Sources: sources, DueAt: s.clock.Now(), Limit: memoryBatchLimit,
	})
}

func (s *DeliveryService) begin(target ports.MemoryTarget) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[target] {
		return false
	}
	s.running[target] = true
	return true
}

func (s *DeliveryService) end(target ports.MemoryTarget) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.running, target)
}

func (s *DeliveryService) deliverDue(ctx context.Context, query ports.MemoryOutboxQuery) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	rows, err := s.store.Due(ctx, query)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	if err := validateMemoryBatch(query, rows); err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	capabilities, err := s.gateway.Capabilities(ctx, query.Target)
	if err != nil {
		return s.finish(ctx, query.Target, rows, gatewayFailure(ctx, err, ports.MemoryCodeHealth))
	}
	limit := query.Limit
	if capabilities.MaxCaptureBatch > 0 {
		limit = min(limit, capabilities.MaxCaptureBatch)
	}
	rows = rows[:min(limit, len(rows))]
	evidence := make([]domain.Evidence, 0, len(rows))
	for _, row := range rows {
		evidence = append(evidence, row.Evidence)
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	err = s.gateway.Capture(ctx, query.Target, evidence)
	if errors.Is(err, ports.ErrMemoryPending) {
		// Keep accepted jobs in the durable outbox without reporting an
		// outage or blocking newer records while the gateway processes them.
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		next := s.clock.Now().Add(30 * time.Second)
		attempts := make(map[string]ports.MemoryAttempt, len(rows))
		for _, row := range rows {
			attempts[row.Evidence.SourceID] = ports.MemoryAttempt{RetryAt: next}
		}
		return 0, s.store.RecordAttempt(ctx, query.Target, attempts)
	}
	var conflict ports.MemoryCaptureConflict
	if errors.As(err, &conflict) {
		return s.finish(ctx, query.Target, rows, conflict)
	}
	return s.finish(ctx, query.Target, rows, gatewayFailure(ctx, err, ports.MemoryCodeUnreachable))
}

func validateMemoryBatch(query ports.MemoryOutboxQuery, rows []ports.MemoryOutboxEntry) error {
	if len(rows) > query.Limit {
		return errMemoryOutbox
	}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if !slices.Contains(query.Sources, row.Evidence.SourceKind) || row.Attempt.Delivered || row.Attempt.Terminal ||
			row.Attempt.RetryAt.After(query.DueAt) || row.Attempt.Failures < 0 || seen[row.Evidence.SourceID] {
			return errMemoryOutbox
		}
		if err := row.Evidence.Validate(); err != nil {
			return err
		}
		seen[row.Evidence.SourceID] = true
	}
	return nil
}

func (s *DeliveryService) finish(ctx context.Context, target ports.MemoryTarget, rows []ports.MemoryOutboxEntry, failure error) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	now := s.clock.Now()
	attempts := make(map[string]ports.MemoryAttempt, len(rows))
	for _, row := range rows {
		state := ports.MemoryAttempt{Delivered: failure == nil}
		if failure != nil {
			state.Failures = min(row.Attempt.Failures, math.MaxInt-1) + 1
			var conflict ports.MemoryCaptureConflict
			state.Terminal = errors.As(failure, &conflict)
			if !state.Terminal {
				state.RetryAt = now.Add(min(time.Second<<min(row.Attempt.Failures, 12), time.Hour))
			}
			errors.As(failure, &state.Failure)
		}
		attempts[row.Evidence.SourceID] = state
	}
	err := s.store.RecordAttempt(ctx, target, attempts)
	if failure != nil || err != nil {
		return 0, errors.Join(failure, err)
	}
	return len(rows), nil
}

func gatewayFailure(ctx context.Context, err error, fallback ports.MemoryFailureCode) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		return nil
	}
	var code ports.MemoryFailureCode
	if errors.As(err, &code) {
		switch code {
		case ports.MemoryCodeAddress, ports.MemoryCodeUnreachable, ports.MemoryCodeRejected,
			ports.MemoryCodePayloadRejected, ports.MemoryCodeHealth, ports.MemoryCodeRemote:
			return code
		}
	}
	return fallback
}
