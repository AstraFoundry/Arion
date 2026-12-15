package domain

import (
	"errors"
)

// MemoryOutboundTarget identifies a supported memory gateway.
type MemoryOutboundTarget string

const (
	// MemoryTargetPowerContext identifies the PowerContext gateway.
	MemoryTargetPowerContext MemoryOutboundTarget = "powercontext"
	// MemoryTargetNowledge identifies the Nowledge gateway.
	MemoryTargetNowledge MemoryOutboundTarget = "nowledge"
)

var (
	// ErrMemoryEndpoint indicates an invalid memory gateway URL.
	ErrMemoryEndpoint = errors.New("invalid_memory_endpoint")
	// ErrMemoryTarget indicates an unknown memory gateway.
	ErrMemoryTarget = errors.New("invalid_memory_target")
)

// MemoryTargetPolicy holds one gateway's endpoint and delivery permissions.
type MemoryTargetPolicy struct {
	// Endpoint is the gateway's base URL. An empty URL disables delivery.
	Endpoint string
	// RemoteConfirmed records the user's permission for remote delivery.
	RemoteConfirmed bool
	// AllowedSources lists the capture sources eligible for delivery.
	AllowedSources []EvidenceSourceKind
}

// MemoryOutboundPolicy holds the independent policies for supported gateways.
type MemoryOutboundPolicy struct {
	// PowerContext is the delivery policy for PowerContext.
	PowerContext MemoryTargetPolicy
	// Nowledge is the delivery policy for Nowledge.
	Nowledge MemoryTargetPolicy
}

// MemoryEndpointIsLoopback validates a gateway URL and classifies it by hostname.
func MemoryEndpointIsLoopback(endpoint string) (bool, error) {
	host, err := memoryEndpointHost(endpoint)
	if err != nil {
		return false, err
	}
	return host == "127.0.0.1" || host == "::1" || host == "localhost", nil
}

// Allows reports whether a gateway may receive evidence from the given source.
func (policy MemoryOutboundPolicy) Allows(target MemoryOutboundTarget, source EvidenceSourceKind) (bool, error) {
	var selected MemoryTargetPolicy
	switch target {
	case MemoryTargetPowerContext:
		selected = policy.PowerContext
	case MemoryTargetNowledge:
		selected = policy.Nowledge
	default:
		return false, ErrMemoryTarget
	}
	if !source.valid() {
		return false, ErrEvidenceSourceKind
	}
	if selected.Endpoint == "" {
		return false, nil
	}
	loopback, err := MemoryEndpointIsLoopback(selected.Endpoint)
	if err != nil || (!loopback && !selected.RemoteConfirmed) {
		return false, err
	}
	for _, allowed := range selected.AllowedSources {
		if allowed == source {
			return true, nil
		}
	}
	return false, nil
}
