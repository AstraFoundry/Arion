package application

import (
	"context"
	"errors"
	"slices"
	"sync"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

var errPortalInferenceDisabled = errors.New("portal_inference_disabled")

// PortalInferenceRouter gates portal work on the recording lifecycle.
// The underlying gateway also schedules it behind polishing.
type PortalInferenceRouter struct {
	gateway  ports.PortalInference
	endpoint ports.EndpointCompleter
	slot     chan struct{}
	mu       sync.Mutex
	active   map[uint64]context.CancelFunc
	nextID   uint64
	paused   chan struct{}
	holds    int
}

func NewPortalInferenceRouter(gateway ports.PortalInference) *PortalInferenceRouter {
	return &PortalInferenceRouter{
		gateway: gateway,
		slot:    make(chan struct{}, 1),
		active:  make(map[uint64]context.CancelFunc),
	}
}

// SetEndpoint installs the local-worker completer used by the loopback
// model endpoint. A nil completer refuses endpoint chat.
func (r *PortalInferenceRouter) SetEndpoint(completer ports.EndpointCompleter) {
	r.mu.Lock()
	r.endpoint = completer
	r.mu.Unlock()
}

// BeginDictation cancels active portal work and suspends new requests until
// the returned function is called. It never waits for the gateway.
func (r *PortalInferenceRouter) BeginDictation() func() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.holds == 0 {
		r.paused = make(chan struct{})
	}
	r.holds++
	for _, cancel := range r.active {
		cancel()
	}
	return sync.OnceFunc(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.holds--
		if r.holds == 0 {
			close(r.paused)
			r.paused = nil
		}
	})
}

// NormalizeTerms submits deterministic candidates from redacted evidence of
// one source. The caller cancels ctx when processing permission changes.
func (r *PortalInferenceRouter) NormalizeTerms(ctx context.Context, prefs MemoryPreferences, source domain.EvidenceSourceKind, terms []string) ([]string, error) {
	if !prefs.Enabled {
		return nil, errPortalInferenceDisabled
	}
	if !slices.Contains(MemorySources, MemorySource(source)) {
		return nil, domain.ErrEvidenceSourceKind
	}
	for _, term := range terms {
		canonical, err := domain.NormalizeHotword(term)
		redacted, _ := domain.RedactEvidence(term)
		if err != nil || canonical != term || redacted != term {
			return nil, domain.ErrInvalidHotword
		}
	}
	route := ports.PortalInferenceLocal
	if prefs.CloudAllowed(MemorySource(source)) {
		route = ports.PortalInferenceCloud
	}
	taskCtx, release, err := r.reserve(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := taskCtx.Err(); err != nil {
		return nil, err
	}
	result, err := r.gateway.NormalizeTerms(taskCtx, ports.TermNormalization{
		Route: route, Source: source, Terms: slices.Clone(terms),
	})
	if cancelErr := taskCtx.Err(); cancelErr != nil {
		return nil, cancelErr
	}
	return result, err
}

func (r *PortalInferenceRouter) reserve(ctx context.Context) (context.Context, func(), error) {
	for ctx.Err() == nil {
		r.mu.Lock()
		pause := r.paused
		if pause == nil {
			taskCtx, cancel := context.WithCancel(ctx)
			r.nextID++
			id := r.nextID
			r.active[id] = cancel
			r.mu.Unlock()
			return taskCtx, func() {
				r.mu.Lock()
				defer r.mu.Unlock()
				delete(r.active, id)
				cancel()
			}, nil
		}
		r.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-pause:
		}
	}
	return nil, nil, ctx.Err()
}
