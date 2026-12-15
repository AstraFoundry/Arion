package application

import (
	"context"
	"slices"
	"strings"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

// CaptureReason identifies the completed action that supplied the evidence.
// Source adapters attest to these events after their own privacy checks.
type CaptureReason uint8

const (
	CaptureDictationCommitted CaptureReason = iota + 1
	CaptureSelectionSaved
	CaptureClipboardTextRecorded
	CaptureAgentUserPrompt
	CaptureAgentAssistantReply
	CaptureScreenRequested
)

type CaptureEvent struct {
	Evidence    domain.Evidence
	Reason      CaptureReason
	SecureField bool
	SecureInput bool
	ArionWindow bool
}

type CaptureService struct {
	store ports.EvidenceStore
	clock ports.Clock
}

func NewCaptureService(store ports.EvidenceStore, clock ports.Clock) *CaptureService {
	return &CaptureService{store: store, clock: clock}
}

// Capture appends redacted evidence and delivery rows in one local operation.
// Its result is the number of newly stored chunks. It performs no inference
// or gateway calls. The caller cancels ctx when capture permission changes.
func (s *CaptureService) Capture(ctx context.Context, prefs MemoryPreferences, event CaptureEvent, targets []ports.MemoryTarget) (int, error) {
	evidence := event.Evidence
	if !prefs.SourceOn(MemorySource(evidence.SourceKind)) ||
		event.SecureField || event.SecureInput || event.ArionWindow ||
		slices.Contains(prefs.ExcludedApps, evidence.AppID) ||
		!event.eligible(prefs) || strings.TrimSpace(evidence.Text) == "" {
		return 0, nil
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if evidence.CapturedAt.IsZero() {
		evidence.CapturedAt = s.clock.Now()
	}
	records, err := domain.PrepareEvidence(evidence)
	if err != nil {
		return 0, err
	}
	return s.store.Append(ctx, records, targets)
}

func (event CaptureEvent) eligible(prefs MemoryPreferences) bool {
	switch event.Evidence.SourceKind {
	case domain.EvidenceDictation:
		return event.Reason == CaptureDictationCommitted
	case domain.EvidenceSelection:
		return event.Reason == CaptureSelectionSaved
	case domain.EvidenceClipboard:
		return event.Reason == CaptureClipboardTextRecorded
	case domain.EvidenceAgents:
		client := AgentClient(event.Evidence.AgentClient)
		return slices.Contains(AgentClients, client) && prefs.AgentOn(client) &&
			(event.Reason == CaptureAgentUserPrompt || event.Reason == CaptureAgentAssistantReply)
	case domain.EvidenceScreen:
		return event.Reason == CaptureScreenRequested
	default:
		return false
	}
}

// PurgeExpired applies the configured retention even while capture is off.
func (s *CaptureService) PurgeExpired(ctx context.Context, prefs MemoryPreferences) error {
	return s.store.PurgeBefore(ctx, s.clock.Now().UTC().AddDate(0, 0, -prefs.Retention()))
}
