package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

type memoryTestClock struct{ now time.Time }

func (c *memoryTestClock) Now() time.Time { return c.now }

type captureTestStore struct {
	ports.EvidenceStore
	records map[string]domain.Evidence
	chunks  []domain.Evidence
	targets []ports.MemoryTarget
	cutoff  time.Time
	err     error
}

func (s *captureTestStore) Append(_ context.Context, records []domain.Evidence, targets []ports.MemoryTarget) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	s.chunks, s.targets = records, targets
	n := 0
	for _, record := range records {
		if _, present := s.records[record.SourceID]; !present {
			s.records[record.SourceID] = record
			n++
		}
	}
	return n, nil
}

func (s *captureTestStore) PurgeBefore(_ context.Context, cutoff time.Time) error {
	s.cutoff = cutoff
	return s.err
}

func TestCaptureMPTA01MPTA02MPTA04(t *testing.T) {
	ctx := context.Background()
	clock := &memoryTestClock{now: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}
	for _, input := range []struct {
		source domain.EvidenceSourceKind
		reason CaptureReason
		client AgentClient
	}{
		{source: domain.EvidenceDictation, reason: CaptureDictationCommitted},
		{source: domain.EvidenceSelection, reason: CaptureSelectionSaved},
		{source: domain.EvidenceClipboard, reason: CaptureClipboardTextRecorded},
		{source: domain.EvidenceAgents, reason: CaptureAgentUserPrompt, client: AgentCodex},
		{source: domain.EvidenceAgents, reason: CaptureAgentAssistantReply, client: AgentClaudeCode},
		{source: domain.EvidenceScreen, reason: CaptureScreenRequested},
	} {
		t.Run(string(input.source)+string(input.client), func(t *testing.T) {
			store := &captureTestStore{records: make(map[string]domain.Evidence)}
			service := NewCaptureService(store, clock)
			event := CaptureEvent{Reason: input.reason, Evidence: domain.Evidence{
				SourceKind: input.source, AppID: "editor", Text: "Some text",
				AgentClient: string(input.client), AgentSession: "session", AgentTurn: "turn",
			}}
			var profile Preferences
			if err := json.Unmarshal([]byte("{}"), &profile); err != nil {
				t.Fatal(err)
			}
			assertCount := func(prefs MemoryPreferences, event CaptureEvent, want int) {
				t.Helper()
				if got, err := service.Capture(ctx, prefs, event, nil); err != nil || got != want {
					t.Fatalf("capture returned (%d, %v), want %d", got, err, want)
				}
			}
			assertCount(profile.Memory, event, 0)
			prefs := MemoryPreferences{Enabled: true, Sources: []MemorySource{MemorySource(input.source)}, Agents: []AgentClient{input.client}}
			assertCount(MemoryPreferences{Enabled: true}, event, 0)
			if input.client != "" {
				assertCount(MemoryPreferences{Enabled: true, Sources: prefs.Sources}, event, 0)
			}
			for _, redactEvent := range []func(*CaptureEvent){
				func(e *CaptureEvent) { e.Reason = 0 },
				func(e *CaptureEvent) { e.SecureField = true },
				func(e *CaptureEvent) { e.SecureInput = true },
				func(e *CaptureEvent) { e.ArionWindow = true },
				func(e *CaptureEvent) { e.Evidence.Text = "  \n" },
			} {
				excluded := event
				redactEvent(&excluded)
				assertCount(prefs, excluded, 0)
			}
			prefs.ExcludedApps = []string{"editor"}
			assertCount(prefs, event, 0)
			prefs.ExcludedApps = nil
			assertCount(prefs, event, 1)
			prefs.Enabled = false
			event.Evidence.Text = "Other text"
			assertCount(prefs, event, 0)
			if len(store.records) != 1 {
				t.Fatal("disabling capture changed the stored records")
			}
		})
	}
}

func TestCaptureMPTA03MPTA05PreparesBeforeLocalAppend(t *testing.T) {
	ctx := context.Background()
	clock := &memoryTestClock{now: time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC)}
	store := &captureTestStore{records: make(map[string]domain.Evidence)}
	service := NewCaptureService(store, clock)
	prefs := MemoryPreferences{Enabled: true, Sources: []MemorySource{MemorySourceSelection}}
	event := CaptureEvent{Reason: CaptureSelectionSaved, Evidence: domain.Evidence{
		SourceKind: domain.EvidenceSelection, Text: "Authorization: Bearer example-secret\n\n" + strings.Repeat("界", domain.MaxEvidenceBytes/2),
	}}
	// Capture requires only the local store, even with a target awaiting delivery.
	targets := []ports.MemoryTarget{{Kind: domain.MemoryTargetNowledge, ID: "connection"}}
	count, err := service.Capture(ctx, prefs, event, targets)
	if err != nil || count < 2 || len(store.targets) != 1 {
		t.Fatalf("first capture added %d chunks, %v", count, err)
	}
	for i, chunk := range store.chunks {
		if chunk.ChunkIndex != i || len(chunk.Text) > domain.MaxEvidenceBytes || strings.Contains(chunk.Text, "example-secret") {
			t.Fatalf("invalid chunk %d", i)
		}
	}
	if store.chunks[0].RedactionCounts[domain.RedactionAuth] != 1 {
		t.Fatal("missing redaction count")
	}
	if count, err := service.Capture(ctx, prefs, event, targets); count != 0 || err != nil {
		t.Fatalf("duplicate capture returned (%d, %v)", count, err)
	}
	if err := service.PurgeExpired(ctx, MemoryPreferences{}); err != nil || !store.cutoff.Equal(clock.now.AddDate(0, 0, -30)) {
		t.Fatalf("unexpected retention cutoff %v, %v", store.cutoff, err)
	}
	store.err = errors.New("STORE_KEY")
	if _, err := service.Capture(ctx, prefs, event, targets); !errors.Is(err, store.err) {
		t.Fatalf("capture returned %v for a locked store", err)
	}
}
