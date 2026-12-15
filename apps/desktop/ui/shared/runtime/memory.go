package runtime

import (
	"strings"

	"arion.local/core/application"
	"arion.local/core/domain"
)

// Memory portal preference values (spec 012).
type (
	MemorySource      = application.MemorySource
	AgentClient       = application.AgentClient
	MemoryEngine      = application.MemoryEngine
	MemoryPreferences = application.MemoryPreferences
)

const (
	MemorySourceDictation      = application.MemorySourceDictation
	MemorySourceSelection      = application.MemorySourceSelection
	MemorySourceClipboard      = application.MemorySourceClipboard
	MemorySourceAgents         = application.MemorySourceAgents
	MemorySourceScreen         = application.MemorySourceScreen
	AgentClaudeCode            = application.AgentClaudeCode
	AgentCodex                 = application.AgentCodex
	MemoryEngineLocal          = application.MemoryEngineLocal
	MemoryEngineCloud          = application.MemoryEngineCloud
	DefaultMemoryRetentionDays = application.DefaultMemoryRetentionDays
	MaxMemoryRetentionDays     = application.MaxMemoryRetentionDays
)

// MemorySources and AgentClients are in settings order.
var (
	MemorySources = application.MemorySources
	AgentClients  = application.AgentClients
)

// Memory gateway targets (MPT-09). Their names are in config.
const (
	MemoryTargetPowerContext = "powercontext"
	MemoryTargetNowledge     = "nowledge"
)

// MemoryTargets lists every target in settings order.
var MemoryTargets = []string{MemoryTargetPowerContext, MemoryTargetNowledge}

// MemoryRemote reports whether a gateway address leaves this device and so
// needs the user's confirmation (MPT-09). An invalid address is not remote;
// connecting reports MemoryCodeAddress for it.
func MemoryRemote(address string) bool {
	loopback, err := domain.MemoryEndpointIsLoopback(strings.TrimSpace(address))
	return err == nil && !loopback
}

// MemoryShortcutOwner is the RecordShortcut owner of the capture shortcut.
const MemoryShortcutOwner = "memory-capture"

// Memory is the memory portal projection. It never holds evidence text,
// OCR text or secrets.
type Memory struct {
	Sources     []MemorySourceStatus
	Agents      []MemoryAgentStatus
	Targets     []MemoryTarget
	Store       MemoryStore
	Suggestions []MemorySuggestion
	Capture     MemoryCapture
	Endpoint    MemoryEndpoint
	MCP         MemoryMCP
}

// Target returns the projection of target id, or a disconnected one.
func (m Memory) Target(id string) MemoryTarget {
	for _, t := range m.Targets {
		if t.ID == id {
			return t
		}
	}
	return MemoryTarget{ID: id, Phase: MemoryDisconnected}
}

// Agent returns the status of client c; Detected is false when unknown.
func (m Memory) Agent(c AgentClient) MemoryAgentStatus {
	for _, a := range m.Agents {
		if a.Client == c {
			return a
		}
	}
	return MemoryAgentStatus{Client: c}
}

// Source returns the status of source s.
func (m Memory) Source(s MemorySource) MemorySourceStatus {
	for _, x := range m.Sources {
		if x.Source == s {
			return x
		}
	}
	return MemorySourceStatus{Source: s}
}

// MemorySourceStatus counts what a source stored and its last failure.
type MemorySourceStatus struct {
	Source  MemorySource
	Records int
	// Failure is one of MemoryCodes; empty when the source works.
	Failure string
}

// MemoryAgentStatus is one agent client's session reader (MPT-04).
type MemoryAgentStatus struct {
	Client AgentClient
	// Detected is true when the client's session directory exists.
	Detected bool
	Records  int
	// Failure is MemoryCodeParseFailed or MemoryCodeUnreadable.
	Failure string
}

// MemoryTargetPhase is a gateway connection's lifecycle.
type MemoryTargetPhase string

const (
	MemoryDisconnected MemoryTargetPhase = "disconnected"
	MemoryVerifying    MemoryTargetPhase = "verifying"
	MemoryConnected    MemoryTargetPhase = "connected"
)

// MemoryTarget is one memory gateway (MPT-09, MPT-10). It has no key.
type MemoryTarget struct {
	ID    string
	Phase MemoryTargetPhase
	// BaseURL is the connected or last tried address.
	BaseURL string
	// Remote is true for a non-loopback address the user confirmed.
	Remote bool
	// Healthy is the last health check's result while connected.
	Healthy bool
	// Sources are the sources this target may receive.
	Sources   []MemorySource
	Pending   int
	Delivered int
	// Failure is one of MemoryCodes; empty when the last attempt worked.
	Failure string
	// Deletion is the result of the last request to delete at the gateway.
	Deletion MemoryDeletion
}

// MemoryDeletion is the outcome of asking a gateway to delete (MPT-10).
type MemoryDeletion string

const (
	MemoryDeletionNone      MemoryDeletion = ""
	MemoryDeletionRequested MemoryDeletion = "requested"
	MemoryDeletionDone      MemoryDeletion = "done"
	MemoryDeletionFailed    MemoryDeletion = "failed"
	// MemoryDeletionUnsupported: the gateway offers no deletion.
	MemoryDeletionUnsupported MemoryDeletion = "unsupported"
)

// MemoryStore is the local evidence store (MPT-06).
type MemoryStore struct {
	Records  int
	Deleting bool
	// Failure is one of MemoryCodes; the store fails closed on it.
	Failure string
}

// MemorySuggestion is a term memory proposes for the vocabulary (MPT-12).
type MemorySuggestion struct {
	ID      string
	Term    string
	Sources []MemorySource
	Count   int
}

// MemoryCapturePhase is the on-demand screen-text capture (MPT-05).
type MemoryCapturePhase string

const (
	MemoryCaptureIdle      MemoryCapturePhase = ""
	MemoryCaptureCapturing MemoryCapturePhase = "capturing"
	MemoryCaptureSaved     MemoryCapturePhase = "saved"
	MemoryCaptureFailed    MemoryCapturePhase = "failed"
)

// MemoryCapture is the last capture's state.
type MemoryCapture struct {
	Phase MemoryCapturePhase
	// Characters is the recognized text length after a save.
	Characters int
	Failure    string
	// Access is false until Screen Recording access is granted on macOS;
	// always true where no permission is needed.
	Access bool
}

// MemoryEndpoint is the loopback model endpoint (MPT-14). It has no key.
type MemoryEndpoint struct {
	Running bool
	// URL is the base address, for example http://127.0.0.1:43123/v1.
	URL string
	// KeyHint is the key's last four characters, for display.
	KeyHint string
	Failure string
}

// MemoryMCP is the read-only MCP server (MPT-16).
type MemoryMCP struct {
	// Command is the command an agent client runs to start the server.
	Command string
	Failure string
}

// Memory failure codes views map to copy.
const (
	MemoryCodeAddress         = "ADDRESS"
	MemoryCodeUnreachable     = "UNREACHABLE"
	MemoryCodeRejected        = "REJECTED"
	MemoryCodePayloadRejected = "PAYLOAD_REJECTED"
	MemoryCodeHealth          = "HEALTH"
	MemoryCodeRemote          = "REMOTE_UNCONFIRMED"
	MemoryCodeStore           = "SECURE_STORE"
	MemoryCodeStoreKey        = "STORE_KEY"
	MemoryCodeStoreCorrupt    = "STORE_CORRUPT"
	MemoryCodeStoreIO         = "STORE_IO"
	MemoryCodeParseFailed     = "PARSE_FAILED"
	MemoryCodeUnreadable      = "UNREADABLE"
	MemoryCodePermission      = "PERMISSION"
	MemoryCodeSecureInput     = "SECURE_INPUT"
	MemoryCodeExcluded        = "EXCLUDED"
	MemoryCodeNoWindow        = "NO_WINDOW"
	MemoryCodeOCR             = "OCR"
	MemoryCodeNoText          = "NO_TEXT"
	MemoryCodePort            = "PORT"
	MemoryCodeOff             = "OFF"
	MemoryCodeInvalidTerm     = "INVALID_TERM"
	// MemoryCodeUnsupported: this platform or target cannot do the request,
	// such as screen text on Windows or deletion at a gateway without it.
	MemoryCodeUnsupported = "UNSUPPORTED"
)

// MemoryCodes lists every failure the memory services report.
var MemoryCodes = []string{MemoryCodeAddress, MemoryCodeUnreachable, MemoryCodeRejected, MemoryCodePayloadRejected,
	MemoryCodeHealth, MemoryCodeRemote, MemoryCodeStore, MemoryCodeStoreKey, MemoryCodeStoreCorrupt, MemoryCodeStoreIO,
	MemoryCodeParseFailed, MemoryCodeUnreadable, MemoryCodePermission, MemoryCodeSecureInput, MemoryCodeExcluded,
	MemoryCodeNoWindow, MemoryCodeOCR, MemoryCodeNoText, MemoryCodePort, MemoryCodeOff, MemoryCodeInvalidTerm,
	MemoryCodeUnsupported}

// MemoryActions are the memory portal's requests. They return at once;
// results arrive in State.Memory. Switches use UpdatePreferences.
type MemoryActions interface {
	// ConnectMemoryTarget checks the gateway's health with the key and
	// stores both only when it passes. remote confirms a non-loopback host.
	ConnectMemoryTarget(id, baseURL, key string, remote bool)
	// DisconnectMemoryTarget deletes the key and the target's outbox.
	DisconnectMemoryTarget(id string)
	// SetMemoryTargetSources sets the sources a target may receive.
	SetMemoryTargetSources(id string, sources []MemorySource)
	// RetryMemoryTarget checks health and resumes delivery now.
	RetryMemoryTarget(id string)
	// CaptureScreenText recognizes the frontmost window's text once.
	CaptureScreenText()
	// AcceptMemorySuggestion adds the term as an explicit hotword.
	AcceptMemorySuggestion(id string) error
	// DismissMemorySuggestion suppresses the term for good.
	DismissMemorySuggestion(id string)
	// DeleteMemory deletes every local record and the outbox; with
	// targets, it also asks each connected target to delete.
	DeleteMemory(targets bool)
	// RegenerateMemoryEndpointKey replaces the endpoint key.
	RegenerateMemoryEndpointKey()
	// CopyMemoryEndpointKey writes the endpoint key to the clipboard.
	CopyMemoryEndpointKey() bool
	// SaveSelectionToMemory stores the current selection offer (MPT-15).
	SaveSelectionToMemory() error
}
