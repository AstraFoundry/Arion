package application

import "slices"

// MemorySource names one kind of evidence the memory portal can capture
// (spec 012, MPT-02).
type MemorySource string

const (
	MemorySourceDictation MemorySource = "dictation"
	MemorySourceSelection MemorySource = "selection"
	MemorySourceClipboard MemorySource = "clipboard"
	MemorySourceAgents    MemorySource = "agents"
	MemorySourceScreen    MemorySource = "screen"
)

// MemorySources lists every source in settings order.
var MemorySources = []MemorySource{
	MemorySourceDictation, MemorySourceSelection, MemorySourceClipboard,
	MemorySourceAgents, MemorySourceScreen,
}

// AgentClient names a local agent whose session files can be read (MPT-04).
type AgentClient string

const (
	AgentClaudeCode AgentClient = "claude-code"
	AgentCodex      AgentClient = "codex"
)

// AgentClients lists every supported client in settings order.
var AgentClients = []AgentClient{AgentClaudeCode, AgentCodex}

// MemoryEngine is where portal inference runs (MPT-08).
type MemoryEngine string

const (
	MemoryEngineLocal MemoryEngine = "local"
	MemoryEngineCloud MemoryEngine = "cloud"
)

const (
	DefaultMemoryRetentionDays = 30
	MinMemoryRetentionDays     = 1
	MaxMemoryRetentionDays     = 365
)

// MemoryPreferences are the memory portal's switches. The zero value is the
// default: everything off. Credentials and target addresses are not
// preferences; targets live with their keystore items.
type MemoryPreferences struct {
	Enabled bool           `json:"enabled,omitempty"`
	Sources []MemorySource `json:"sources,omitempty"`
	Agents  []AgentClient  `json:"agents,omitempty"`
	// CaptureShortcut is the screen-text capture shortcut; empty is off.
	CaptureShortcut string `json:"captureShortcut,omitempty"`
	// ExcludedApps are app identifiers no source captures from.
	ExcludedApps []string `json:"excludedApps,omitempty"`
	// RetentionDays zero means DefaultMemoryRetentionDays.
	RetentionDays int          `json:"retentionDays,omitempty"`
	Engine        MemoryEngine `json:"engine,omitempty"`
	// CloudSources are the sources the user confirmed for cloud processing.
	CloudSources  []MemorySource `json:"cloudSources,omitempty"`
	SceneHotwords bool           `json:"sceneHotwords,omitempty"`
	// Endpoint serves the LLM gateway on loopback to local gateways (MPT-14).
	Endpoint bool `json:"endpoint,omitempty"`
	// MCP allows the read-only MCP server (MPT-16).
	MCP bool `json:"mcp,omitempty"`
}

// SourceOn reports whether the portal and source are both on.
func (m MemoryPreferences) SourceOn(s MemorySource) bool {
	return m.Enabled && slices.Contains(m.Sources, s)
}

// AgentOn reports whether agent sessions of client c are read.
func (m MemoryPreferences) AgentOn(c AgentClient) bool {
	return m.SourceOn(MemorySourceAgents) && slices.Contains(m.Agents, c)
}

// Retention is the effective retention in days.
func (m MemoryPreferences) Retention() int {
	if m.RetentionDays == 0 {
		return DefaultMemoryRetentionDays
	}
	return m.RetentionDays
}

// CloudAllowed reports whether text of source s may be processed in the
// cloud: the engine is cloud and the user confirmed that source.
func (m MemoryPreferences) CloudAllowed(s MemorySource) bool {
	return m.Engine == MemoryEngineCloud && slices.Contains(m.CloudSources, s)
}

// normalize drops unknown and duplicate values and repairs an out-of-range
// retention. It reports whether anything changed.
func (m MemoryPreferences) normalize() (MemoryPreferences, bool) {
	changed := false
	if s, c := knownOnly(m.Sources, MemorySources); c {
		m.Sources, changed = s, true
	}
	if s, c := knownOnly(m.CloudSources, MemorySources); c {
		m.CloudSources, changed = s, true
	}
	if s, c := knownOnly(m.Agents, AgentClients); c {
		m.Agents, changed = s, true
	}
	if m.Engine != "" && m.Engine != MemoryEngineLocal && m.Engine != MemoryEngineCloud {
		m.Engine, changed = "", true
	}
	if m.RetentionDays != 0 && (m.RetentionDays < MinMemoryRetentionDays || m.RetentionDays > MaxMemoryRetentionDays) {
		m.RetentionDays, changed = 0, true
	}
	return m, changed
}

// knownOnly keeps the known values of in, in the order of known, once each.
func knownOnly[T comparable](in, known []T) ([]T, bool) {
	var out []T
	for _, k := range known {
		if slices.Contains(in, k) {
			out = append(out, k)
		}
	}
	return out, !slices.Equal(in, out)
}
