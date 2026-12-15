package domain

import (
	"errors"
	"testing"
)

// MPT-09: only the specified hosts receive loopback treatment.
func TestMemoryEndpointIsLoopback(t *testing.T) {
	for _, tc := range []struct {
		endpoint string
		loopback bool
		err      error
	}{
		{"http://127.0.0.1:8123", true, nil},
		{"http://[::1]:8123", true, nil},
		{"https://LOCALHOST/gateway", true, nil},
		{"https://example.test", false, nil},
		{"http://127.0.0.2", false, nil},
		{"http://[::ffff:127.0.0.1]", false, nil},
		{"http://localhost.example.test", false, nil},
		{"http://localhost.", false, nil},
		{"file:///localhost", false, ErrMemoryEndpoint},
		{"http://user:password@localhost", false, ErrMemoryEndpoint},
		{"http://localhost:65536", false, ErrMemoryEndpoint},
		{"HTTP://[2001:db8::1]:80/path?q", false, nil},
		{"http://192.168.1.20:8000", false, nil},
		{"http://[::1", false, ErrMemoryEndpoint},
		{"http://[1::2::3]", false, ErrMemoryEndpoint},
		{"http://[fe80::1%25en0]", false, ErrMemoryEndpoint},
		{"http://localhost:", false, ErrMemoryEndpoint},
		{"http://", false, ErrMemoryEndpoint},
		{"localhost:8000", false, ErrMemoryEndpoint},
	} {
		got, err := MemoryEndpointIsLoopback(tc.endpoint)
		if got != tc.loopback || !errors.Is(err, tc.err) {
			t.Errorf("MemoryEndpointIsLoopback(%q) = %v, %v; want %v, %v", tc.endpoint, got, err, tc.loopback, tc.err)
		}
	}
}

// MPT-09 and MPT-A07: remote confirmation and per-target source permission are independent.
func TestMemoryOutboundPolicyAllows(t *testing.T) {
	policy := MemoryOutboundPolicy{
		PowerContext: MemoryTargetPolicy{Endpoint: "https://example.test", AllowedSources: []EvidenceSourceKind{EvidenceSelection}},
		Nowledge:     MemoryTargetPolicy{Endpoint: "http://localhost"},
	}
	check := func(target MemoryOutboundTarget, source EvidenceSourceKind, want bool, wantErr error) {
		t.Helper()
		if got, err := policy.Allows(target, source); got != want || !errors.Is(err, wantErr) {
			t.Fatalf("Allows(%q, %q) = %v, %v; want %v, %v", target, source, got, err, want, wantErr)
		}
	}
	check(MemoryTargetPowerContext, EvidenceSelection, false, nil)
	check(MemoryTargetNowledge, EvidenceSelection, false, nil)
	policy.PowerContext.RemoteConfirmed = true
	check(MemoryTargetPowerContext, EvidenceSelection, true, nil)
	check(MemoryTargetPowerContext, EvidenceClipboard, false, nil)
	check(MemoryTargetNowledge, EvidenceSelection, false, nil)
	policy.Nowledge.AllowedSources = []EvidenceSourceKind{EvidenceClipboard}
	check(MemoryTargetNowledge, EvidenceClipboard, true, nil)
	policy.Nowledge.Endpoint = ""
	check(MemoryTargetNowledge, EvidenceClipboard, false, nil)
	check(MemoryTargetNowledge, "unknown", false, ErrEvidenceSourceKind)
	check("unknown", EvidenceSelection, false, ErrMemoryTarget)
}
