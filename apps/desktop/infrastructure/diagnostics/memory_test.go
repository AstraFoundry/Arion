package diagnostics

import (
	"testing"
	"time"
)

func TestMemoryMPT18DiagnosticUsesClosedFields(t *testing.T) {
	d := MemoryDiagnostic{Operation: "deliver", Source: "dictation", Target: "powercontext", Failure: "PAYLOAD_REJECTED"}
	entry := Entry{At: time.Now(), Event: "memory_failed", Memory: &d}
	if !entry.valid() {
		t.Fatal("valid portal failure rejected")
	}
	endpoint := Entry{At: time.Now(), Event: "memory_endpoint", Outcome: "ok", DurationMs: 1, Memory: &MemoryDiagnostic{Operation: "endpoint", Source: "endpoint"}}
	if !endpoint.valid() {
		t.Fatal("endpoint request log rejected")
	}
	endpoint.Memory = &MemoryDiagnostic{Operation: "endpoint", Source: "endpoint", Failure: "hello"}
	if endpoint.valid() {
		t.Fatal("endpoint content accepted")
	}
	for _, value := range []MemoryDiagnostic{
		{Operation: "example transcript", Failure: "IO_FAILED"},
		{Operation: "agents", Source: "/example/session.jsonl", Failure: "UNREADABLE"},
		{Operation: "connect", Target: "https://example.test", Failure: "ADDRESS"},
		{Operation: "connect", Target: "nowledge", Failure: "raw external error"},
	} {
		entry.Memory = &value
		if entry.valid() {
			t.Fatal("unrecognized portal diagnostic accepted")
		}
	}
}
