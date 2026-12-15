// Package diagnostics stores bounded, content-free local support logs.
package diagnostics

import (
	"arion.local/models"
	"context"
	"encoding/hex"
	"errors"
	"math"
	"regexp"
	"sync"
	"time"

	"arion.local/core/contracts"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

// Entry deliberately has no message, error object or arbitrary attribute map.
// Strings are checked against closed sets before writing and again on export.
type Entry struct {
	CloudModels     *CloudModelsDiagnostic     `json:"cloudModels,omitempty"`
	ClipboardTarget *ClipboardTargetDiagnostic `json:"clipboardTarget,omitempty"`
	InputMethod     *InputMethodDiagnostic     `json:"inputMethod,omitempty"`
	Memory          *MemoryDiagnostic          `json:"memory,omitempty"`
	QueueDepth      int                        `json:"queueDepth,omitempty"`
	QueueOverflow   bool                       `json:"queueOverflow,omitempty"`
	Run             string                     `json:"run,omitempty"`
	ModelID         string                     `json:"modelId,omitempty"`
	Capability      string                     `json:"capability,omitempty"`
	Phase           string                     `json:"phase,omitempty"`
	Reason          string                     `json:"reason,omitempty"`
	Reads           int                        `json:"reads,omitempty"`
	Failures        int                        `json:"failures,omitempty"`

	At         time.Time           `json:"at"`
	Event      string              `json:"event"`
	Session    string              `json:"session,omitempty"`
	Generation uint64              `json:"generation,omitempty"`
	Sequence   uint64              `json:"sequence,omitempty"`
	State      domain.SessionState `json:"state,omitempty"`
	Outcome    string              `json:"outcome,omitempty"`
	NoInput    bool                `json:"noInput,omitempty"`
	Code       domain.ErrorCode    `json:"code,omitempty"`
	DurationMs float64             `json:"durationMs,omitempty"`
	Count      int                 `json:"count,omitempty"`
}

var modelIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,95}$`)

var diagnosticCatalog = sync.OnceValues(models.Load)

var errInvalidEntry = errors.New("invalid diagnostic entry")

// MemoryDiagnostic records portal failures without evidence or credentials.
type MemoryDiagnostic struct {
	Operation string `json:"operation"`
	Source    string `json:"source,omitempty"`
	Target    string `json:"target,omitempty"`
	Failure   string `json:"failure"`
}

func (d MemoryDiagnostic) valid() bool {
	switch d.Operation {
	case "endpoint":
		if d.Source != "endpoint" || d.Target != "" {
			return false
		}
		switch d.Failure {
		case "", "PORT", "FORBIDDEN", "UNAUTHORIZED", "NOT_IMPLEMENTED", "NOT_FOUND", "BAD_REQUEST", "MODEL_MISSING", "IO_FAILED", "OFF", "CANCELLED", "TIMEOUT", "SECURE_STORE", "STORE_KEY":
			return true
		}
		return false
	case "mcp":
		if d.Source != "" || d.Target != "" {
			return false
		}
		switch d.Failure {
		case "PORT", "IO_FAILED", "OFF":
			return true
		}
		return false
	case "store", "capture", "agents", "connect", "disconnect", "sources", "retry", "deliver", "delete", "suggest", "accept", "dismiss", "inference":
	default:
		return false
	}
	switch d.Source {
	case "", "dictation", "selection", "clipboard", "agents", "screen":
	default:
		return false
	}
	switch d.Target {
	case "", "powercontext", "nowledge":
	default:
		return false
	}
	switch d.Failure {
	case "ADDRESS", "UNREACHABLE", "REJECTED", "PAYLOAD_REJECTED", "HEALTH", "REMOTE_UNCONFIRMED", "SECURE_STORE", "STORE_KEY", "STORE_CORRUPT", "STORE_IO", "PARSE_FAILED", "UNREADABLE", "PERMISSION", "SECURE_INPUT", "EXCLUDED", "NO_WINDOW", "OCR", "NO_TEXT", "OFF", "INVALID_TERM", "UNSUPPORTED", "CANCELLED", "TIMEOUT", "MODEL_MISSING", "IO_FAILED":
		return true
	}
	return false
}

func (e Entry) valid() bool {
	if e.NoInput && (e.Event != "commit_result" || e.Outcome != string(contracts.Copied) || e.Code != "") {
		return false
	}
	switch e.Event {
	case "cloud_fallback":
		if e.Reason != domain.ReasonCloudConnection && e.Reason != domain.ReasonCloudTimeout && e.Reason != domain.ReasonCloudTokenNetwork {
			return false
		}
	case "memory_failed", "memory_endpoint":
	case "cloud_models_failed":
	case "clipboard_target":
	case "keyboard_ranking_trace", "keyboard_ranking", "keyboard_ranking_configuration", "app_started", "app_stopped", "preferences_repaired", "preferences_save", "usage_load", "usage_save", "vocabulary_key", "vocabulary_load", "vocabulary_save", "vocabulary_recall", "edit_learning", "e2e_listen", "ime_listen", "ime_native", "ime_source_state", "ime_setup_started", "ime_setup_completed", "ime_setup_cancelled", "ime_setup_failed", "ime_install_started", "ime_install_failed", "ime_install_pending", "ime_install_completed", "ime_settings_open", "ime_remove", "consent_guide", "hold_register", "permissions_changed", "devices_list", "model_status", "rewrite_status", "model_activate", "update_check", "update_install", "update_state", "update_notification", "product_notification", "export_started", "export_completed", "export_failed", "export_cancelled", "events_dropped", "session_state", "session_error", "correction_ready", "commit_result", "first_draft", "target_capture", "recognizer_create", "audio_start", "audio_device_wait", "audio_context_init", "audio_device_select", "audio_device_init", "audio_device_reuse", "audio_device_start", "audio_stop", "recognizer_finish", "acoustic_finalize", "context_read", "rewrite_final", "target_commit", "segment_queue", "rewrite_validation", "dictation_toggle", "dictation_cancel", "power_suspend", "screen_locked", "hold_start", "hold_stop", "hold_cancel", "selection_watch":
	default:
		return false
	}
	if (e.Event == "cloud_models_failed") != (e.CloudModels != nil) || (e.CloudModels != nil && !e.CloudModels.valid()) {
		return false
	}
	if (e.Event == "memory_failed" || e.Event == "memory_endpoint") != (e.Memory != nil) || (e.Memory != nil && !e.Memory.valid()) {
		return false
	}
	if e.Event == "memory_endpoint" && e.Memory.Operation != "endpoint" {
		return false
	}
	if (e.Event == "ime_native") != (e.InputMethod != nil) || (e.InputMethod != nil && !e.InputMethod.valid()) {
		return false
	}
	if (e.Event == "clipboard_target") != (e.ClipboardTarget != nil) || (e.ClipboardTarget != nil && !e.ClipboardTarget.valid()) {
		return false
	}
	for _, id := range []string{e.Run, e.Session} {
		if id != "" {
			b, err := hex.DecodeString(id)
			if err != nil || len(b) != 8 {
				return false
			}
		}
	}
	if e.ModelID != "" && !modelIDPattern.MatchString(e.ModelID) {
		return false
	}

	switch e.State {
	case "", domain.Idle, domain.Preparing, domain.Capturing, domain.Finalizing, domain.Reviewing, domain.Committing, domain.Completed, domain.Cancelled, domain.Failed:
	default:
		return false
	}
	switch e.Outcome {
	case "uncertain", "generated", "no_context", "no_comparable_candidates", "", "absent", "discovering", "pending", "installed", "selected", "learned", "cleared", "not_found", "outside", "too_large", "rewrite", "no_pair", "markup", "length", "new_number", "unsupported_content", "negation_dropped", "final_value_dropped", "content_dropped", "uncertainty_dropped", "context_copied", "ok", "failed", "cancelled", "unselected", "provisioning", "loading", "ready", "unsupported", "off", "downloading", "verifying", "extracting", "granted", "denied", "restricted", "undetermined", "accepted", "timeout", "unavailable", "preview", "applied", "not_applied", "unknown", "copied", "unchanged", "empty", "truncated", "too_long", "meaning_changed", "unsafe", "invalid", "rejected":
	default:
		return false
	}
	switch e.Capability {
	case "", "microphone", "accessibility", "input_monitoring", "screen_recording", "speech", "rewrite":
	default:
		return false
	}
	if !validPhase(e.Phase) || !validReason(e.Reason) {
		return false
	}
	return e.QueueDepth >= 0 && e.Reads >= 0 && e.Failures >= 0 && validCode(e.Code) && !e.At.IsZero() && !math.IsNaN(e.DurationMs) && !math.IsInf(e.DurationMs, 0) && e.DurationMs >= 0 && e.Count >= 0
}

func validPhase(phase string) bool {
	switch phase {
	case "", "downloading", "verifying", "extracting", "ready", "discovery", "enable", "selection", "connection",
		domain.PhaseSetup, domain.PhasePreparation, domain.PhaseFormatting, domain.PhaseWorker:
		return true
	}
	return false
}

func validReason(reason string) bool {
	switch reason {
	case domain.DetailContextWindowNodes, domain.DetailContextWindowDepth, domain.DetailContextWindowText, domain.DetailContextWindowRange, domain.DetailContextWindowFrame, domain.DetailContextWindowEmpty, domain.DetailContextWindowTimeout,
		"context_window_selected", "completion_phonetic_mismatch", "completion_comparison_rejected", "no_comparable_candidates", "navigation", "input_bounds", "caret_not_at_end", "non_chinese", "stale_revision", "ranking_disabled", "freeze", "invalid_request", "superseded", "delivery_failed", "proposal_sent", "proposal_applied", "context_target", "context_capture", "context_read", "context_marked_mismatch", "context_bounds", "", "idle", "focus_lost", "cleared", "next_dictation", "max_time", "abandoned", "no_baseline",
		domain.ReasonRewritePipelineLoad, domain.ReasonRewriteControlInput, domain.ReasonRewritePreparation, domain.ReasonRewritePromptBuild, domain.ReasonRewriteTruncated, domain.ReasonRewriteTimeout, domain.ReasonRewriteCancelled, domain.ReasonSpellingCoverageInvalid, domain.ReasonSpellingChoiceInvalid, domain.ReasonSpellingSpanMismatch,
		domain.ReasonCloudPrefillUnsupported, domain.ReasonCloudModelMissing, domain.ReasonCloudNotConnected, domain.ReasonCloudTokenRejected, domain.ReasonCloudTokenNetwork, domain.ReasonCloudTokenInvalid, domain.ReasonCloudProviderOpen, domain.ReasonCloudModelLookup, domain.ReasonCloudRoleUnsupported, domain.ReasonCloudInvalidUTF8, domain.ReasonCloudReasoningRequired, domain.ReasonCloudRejected, domain.ReasonCloudForbidden, domain.ReasonCloudQuotaExhausted, domain.ReasonCloudRateLimited, domain.ReasonCloudModelNotFound, domain.ReasonCloudBadRequest, domain.ReasonCloudServerError, domain.ReasonCloudConnection, domain.ReasonCloudTimeout, domain.ReasonCloudResponseInvalid, domain.ReasonCloudUnsupported, domain.ReasonCloudNetwork,
		domain.ReasonWorkerMissing, domain.ReasonWorkerUnsupported, domain.ReasonWorkerStart, domain.ReasonWorkerWrite, domain.ReasonWorkerExited, domain.ReasonWorkerFailed:
		return true
	}
	return false
}

func validCode(code domain.ErrorCode) bool {
	switch code {
	case "", "IO_FAILED", domain.CodePermissionDenied, domain.CodeModelMissing, domain.CodeModelUnsupported, domain.CodeAudioDiscontinuity, domain.CodeTargetChanged, domain.CodeTargetUnsupported, domain.CodeStaleRevision, domain.CodeCancelled, domain.CodeInsertionUncertain, domain.CodeClipboardUnavailable, domain.CodeClipboardRestoreFailed, domain.CodeSyncUnauthorized, domain.CodeSyncConflict, domain.CodeContractUnsupported, domain.CodeDeviceUnavailable, domain.CodeInvalidTransition, domain.CodeSessionBusy, domain.CodeNoSpeech, domain.CodeArtifactUnverified, domain.CodeProvisioningFailed, domain.CodeSecureFieldBlocked, domain.CodeEvaluationUnavailable, domain.CodeRewriteRejected, domain.CodeRewriteTimeout:
		return true
	}
	return false
}

// Known models are checked at ingestion. Historical catalog IDs remain readable
// after an update removes a bundle; exports still enforce the bounded ID syntax.
func knownModel(id string) bool {
	if id == "" {
		return true
	}
	catalog, err := diagnosticCatalog()
	if err != nil {
		return false
	}
	_, bundle := catalog.Bundle(id)
	_, artifact := catalog.Artifact(id)
	_, rewriter := catalog.Rewriter(id)
	_, keyboard := catalog.KeyboardRanker(id)
	return bundle || artifact || rewriter || keyboard
}

// Failure never serializes an error's message or unrecognized code.
func Failure(err error) domain.ErrorCode {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return domain.CodeCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return domain.CodeRewriteTimeout
	}
	code := domain.CodeOf(err)
	if code != "" && validCode(code) {
		return code
	}
	return "IO_FAILED"
}

// Observe implements the domain diagnostic port. Core cannot send content.
func (r *Recorder) Observe(d ports.Diagnostic) {
	r.Record(Entry{Event: string(d.Stage), Session: d.Identity.SessionID, Generation: d.Identity.Generation,
		DurationMs: float64(d.Duration.Microseconds()) / 1000, QueueDepth: d.QueueDepth, QueueOverflow: d.QueueOverflow,
		Outcome: string(d.Verdict), Code: FailureCode(d.Failure), Phase: DiagnosticPhase(d.Phase), Reason: DiagnosticReason(d.Reason)})
}

func DiagnosticPhase(phase string) string {
	if validPhase(phase) {
		return phase
	}
	return ""
}

func DiagnosticReason(reason string) string {
	if validReason(reason) {
		return reason
	}
	return ""
}

func FailureCode(code domain.ErrorCode) domain.ErrorCode {
	if validCode(code) {
		return code
	}
	return domain.CodeContractUnsupported
}

// Session projects only safe fields; text, raw, source, detail, target and scene
// never enter the recorder. Drafts are sampled once per session, audio ignored.
func (r *Recorder) Session(e contracts.Event) {
	name := ""
	switch e.Kind {
	case contracts.DraftReplaced:
		r.mu.Lock()
		first := r.draftSession == e.SessionID && !r.drafted
		if first {
			r.drafted = true
		}
		r.mu.Unlock()
		if !first {
			return
		}
		name = "first_draft"
	case contracts.SessionStateChanged:
		if e.State == domain.Preparing {
			r.mu.Lock()
			r.draftSession, r.drafted = e.SessionID, false
			r.mu.Unlock()
		}
		name = "session_state"
	case contracts.ErrorOccurred:
		name = "session_error"
	case contracts.CorrectionReady:
		name = "correction_ready"
	case contracts.CommitResultReady:
		name = "commit_result"
	default:
		return
	}
	outcome := string(e.Outcome)
	if e.Kind == contracts.CorrectionReady {
		switch e.Rewrite {
		case "", "accepted", "timeout", "unavailable", "empty", "truncated", "markup", "length", "new_number", "unsupported_content", "negation_dropped", "final_value_dropped", "content_dropped", "uncertainty_dropped", "context_copied":
			outcome = e.Rewrite
		default:
			outcome = "rejected"
		}
	}
	r.Record(Entry{Event: name, Session: e.SessionID, Generation: e.Generation, Sequence: e.Sequence,
		State: e.State, Outcome: outcome, NoInput: e.Kind == contracts.CommitResultReady && e.NoInput, Code: FailureCode(e.Error), DurationMs: e.AtMs})
}
