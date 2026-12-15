package application

import (
	"encoding/json"
	"slices"
	"testing"
)

// MPT-A01: an old profile without memory loads with the portal off.
func TestMemoryPreferencesDefaultOff(t *testing.T) {
	var p Preferences
	if err := json.Unmarshal([]byte(`{"version":1}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.Memory.Enabled || p.Memory.SourceOn(MemorySourceDictation) || p.Memory.SceneHotwords || p.Memory.Endpoint {
		t.Fatalf("memory on by default: %+v", p.Memory)
	}
	if p.Memory.Retention() != DefaultMemoryRetentionDays {
		t.Fatalf("retention %d", p.Memory.Retention())
	}
	b, _ := json.Marshal(DefaultPreferences("darwin"))
	var raw map[string]any
	_ = json.Unmarshal(b, &raw)
	if _, ok := raw["memory"]; ok {
		t.Fatal("default preferences write a memory field")
	}
}

func TestMemoryPreferencesSwitches(t *testing.T) {
	m := MemoryPreferences{Sources: []MemorySource{MemorySourceAgents}, Agents: []AgentClient{AgentCodex}}
	if m.SourceOn(MemorySourceAgents) || m.AgentOn(AgentCodex) {
		t.Fatal("source on without the master switch")
	}
	m.Enabled = true
	if !m.AgentOn(AgentCodex) || m.AgentOn(AgentClaudeCode) || m.SourceOn(MemorySourceScreen) {
		t.Fatal("switches not independent")
	}
	m.CloudSources = []MemorySource{MemorySourceAgents}
	if m.CloudAllowed(MemorySourceAgents) {
		t.Fatal("cloud allowed while engine is local")
	}
	m.Engine = MemoryEngineCloud
	if !m.CloudAllowed(MemorySourceAgents) || m.CloudAllowed(MemorySourceScreen) {
		t.Fatal("cloud confirmation not per source")
	}
}

func TestMemoryPreferencesNormalize(t *testing.T) {
	m := MemoryPreferences{
		Sources:       []MemorySource{"screen", "bogus", "dictation", "screen"},
		Agents:        []AgentClient{"cursor", AgentCodex},
		Engine:        "edge",
		RetentionDays: 400,
	}
	got, changed := m.normalize()
	if !changed {
		t.Fatal("not repaired")
	}
	if !slices.Equal(got.Sources, []MemorySource{MemorySourceDictation, MemorySourceScreen}) ||
		!slices.Equal(got.Agents, []AgentClient{AgentCodex}) || got.Engine != "" || got.RetentionDays != 0 {
		t.Fatalf("normalize: %+v", got)
	}
	if _, changed := got.normalize(); changed {
		t.Fatal("normalize is not idempotent")
	}
}
