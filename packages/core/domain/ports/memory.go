package ports

import (
	"context"
	"errors"
	"time"

	"arion.local/core/domain"
)

type Clock interface {
	Now() time.Time
}

// MemoryTarget identifies one connection. Reconnecting allocates a fresh ID.
// The gateway resolves the endpoint and credentials for this exact connection.
type MemoryTarget struct {
	Kind domain.MemoryOutboundTarget
	ID   string
}

type MemoryScope struct {
	AppID      string
	Host       string
	Repository string
}

type MemoryRecallRequest struct {
	// VocabularyOnly requests evidence bodies without model instructions,
	// citations or serialization. Agent-facing recall preserves trust boundaries.
	VocabularyOnly bool
	// MaxTextBytes bounds each prepared context at the gateway. Zero uses the provider default.
	MaxTextBytes int
	Scope        MemoryScope
	Query        string
	Deadline     time.Time
}

type MemoryGatewayCapabilities struct {
	MaxCaptureBatch int
	Recall          bool
	Delete          bool
}

// MemoryGateway adapters must honor cancellation and report content-free
// errors. Capture preserves SourceID as the idempotency key for every record.
// Recall returns evidence with an original source, stable ID and capture time
// when available. Delete requests removal of evidence supplied by Arion.
type MemoryGateway interface {
	Health(context.Context, MemoryTarget) error
	Capabilities(context.Context, MemoryTarget) (MemoryGatewayCapabilities, error)
	Capture(context.Context, MemoryTarget, []domain.Evidence) error
	Recall(context.Context, MemoryTarget, MemoryRecallRequest) ([]domain.Evidence, error)
	Delete(context.Context, MemoryTarget) error
}

// MemoryFailureCode values are consumed by the desktop runtime.
type MemoryFailureCode string

const (
	MemoryCodeAddress         MemoryFailureCode = "ADDRESS"
	MemoryCodeUnreachable     MemoryFailureCode = "UNREACHABLE"
	MemoryCodeRejected        MemoryFailureCode = "REJECTED"
	MemoryCodePayloadRejected MemoryFailureCode = "PAYLOAD_REJECTED"
	MemoryCodeHealth          MemoryFailureCode = "HEALTH"
	MemoryCodeRemote          MemoryFailureCode = "REMOTE_UNCONFIRMED"
	MemoryCodeUnsupported     MemoryFailureCode = "UNSUPPORTED"
)

func (code MemoryFailureCode) Error() string { return string(code) }

// ErrMemoryPending means the remote job was accepted but still needs verification.
var ErrMemoryPending = errors.New("MEMORY_PENDING")

// MemoryCaptureConflict identifies an immutable source_id collision.
type MemoryCaptureConflict struct{}

func (MemoryCaptureConflict) Error() string { return MemoryCodePayloadRejected.Error() }
func (MemoryCaptureConflict) Unwrap() error { return MemoryCodePayloadRejected }

type MemoryAttempt struct {
	Failures  int
	RetryAt   time.Time
	Failure   MemoryFailureCode
	Delivered bool
	Terminal  bool
}

type MemoryOutboxEntry struct {
	Evidence domain.Evidence
	Attempt  MemoryAttempt
}

type MemoryOutboxQuery struct {
	Target  MemoryTarget
	Sources []domain.EvidenceSourceKind
	DueAt   time.Time
	Limit   int
}

type MemorySearch struct {
	Scope MemoryScope
	Query string
	Limit int
}

// EvidenceStore retains only redacted evidence in authenticated encrypted
// storage. Append deduplicates by SourceID and commits evidence and all its
// delivery rows atomically. Retrying Append preserves existing attempt state.
// Operations honor cancellation and return content-free errors.
type EvidenceStore interface {
	Append(context.Context, []domain.Evidence, []MemoryTarget) (int, error)
	// Due filters by connection, source and retry time. Retained evidence
	// without a row for a newly connected target starts with a zero attempt.
	Due(context.Context, MemoryOutboxQuery) ([]MemoryOutboxEntry, error)
	// RecordAttempt updates each listed row atomically and never recreates
	// rows removed by purge, DeleteAll or DropTarget.
	RecordAttempt(context.Context, MemoryTarget, map[string]MemoryAttempt) error
	DropTarget(context.Context, MemoryTarget) error
	Search(context.Context, MemorySearch) ([]domain.Evidence, error)
	PurgeBefore(context.Context, time.Time) error
	DeleteAll(context.Context) error
	// TermStatistics supplies distinct evidence observations with their
	// dates and sources for domain-level counting, filtering and ranking. A
	// zero scope includes all retained evidence.
	TermStatistics(context.Context, MemoryScope) ([]domain.Evidence, error)
}

// SuggestionStore persists suppression across restarts in encrypted storage.
type SuggestionStore interface {
	Suppressed(context.Context) ([]string, error)
	Suppress(context.Context, string) error
}

type PortalInferenceRoute string

const (
	PortalInferenceLocal PortalInferenceRoute = "local"
	PortalInferenceCloud PortalInferenceRoute = "cloud"
)

// TermNormalization is the portal's only inference task. Terms are
// deterministic candidates extracted from redacted evidence of one source.
type TermNormalization struct {
	Route  PortalInferenceRoute
	Source domain.EvidenceSourceKind
	Terms  []string
}

// PortalInference routes through the Arion LLM gateway, behind dictation and
// polishing. NormalizeTerms honors cancellation and returns one proposal per
// input term in input order. Cloud requires a connected model. Errors contain
// stable codes without request or response content.
type PortalInference interface {
	NormalizeTerms(context.Context, TermNormalization) ([]string, error)
}
