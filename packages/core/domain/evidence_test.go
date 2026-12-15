package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// MPT-A03: capture identity is deterministic and follows UTC days or agent turns.
func TestEvidenceSourceID(t *testing.T) {
	input := Evidence{
		SourceKind: EvidenceSelection,
		AppID:      "test.editor",
		Text:       "One capture",
		CapturedAt: time.Date(2026, 1, 2, 0, 30, 0, 0, time.FixedZone("UTC+1", 3600)),
	}
	id := func(input Evidence) string {
		t.Helper()
		records, err := PrepareEvidence(input)
		if err != nil || len(records) != 1 {
			t.Fatalf("PrepareEvidence returned %d records, err = %v", len(records), err)
		}
		return records[0].SourceID
	}
	first := id(input)
	if id(input) != first {
		t.Fatal("same capture changed its ID")
	}
	input.Text = " One\n capture "
	input.CapturedAt = input.CapturedAt.UTC()
	if id(input) != first {
		t.Fatal("normalized text and equivalent timestamp changed the ID")
	}
	input.CapturedAt = input.CapturedAt.Add(time.Hour)
	if id(input) == first {
		t.Fatal("capture on another UTC day reused the ID")
	}
	input.SourceKind = EvidenceAgents
	input.AgentClient, input.AgentSession, input.AgentTurn = "codex", "session-1", "turn-1"
	agentID := id(input)
	input.Text = "Updated capture"
	input.AppID = "test.other-editor"
	input.CapturedAt = input.CapturedAt.Add(24 * time.Hour)
	if id(input) != agentID {
		t.Fatal("agent identity changed with text, app or day")
	}
	for _, component := range []*string{&input.AgentClient, &input.AgentSession, &input.AgentTurn} {
		original := *component
		*component += "-other"
		if id(input) == agentID {
			t.Fatal("different agent identity reused the ID")
		}
		*component = original
	}
}

// MPT-A03: prefer useful paragraph and sentence boundaries, then whole runes.
func TestPrepareEvidenceChunkBoundaries(t *testing.T) {
	paragraph := strings.Repeat("a", MaxEvidenceBytes*3/4) + "\n\n"
	sentence := "Short paragraph\n\n" + strings.Repeat("b", MaxEvidenceBytes*3/4) + "。"
	runes := "Short sentence. " + strings.Repeat("界", (MaxEvidenceBytes-len("Short sentence. "))/3)
	for _, tc := range []struct{ name, first, second string }{
		{"paragraph", paragraph, "Later sentence. " + strings.Repeat("c", MaxEvidenceBytes/2)},
		{"sentence", sentence, strings.Repeat("c", MaxEvidenceBytes/2)},
		{"runes", runes, strings.Repeat("界", 10)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			records, err := PrepareEvidence(Evidence{SourceKind: EvidenceScreen, CapturedAt: time.Now(), Text: tc.first + tc.second})
			if err != nil || len(records) != 2 {
				t.Fatalf("PrepareEvidence returned %d records, err = %v", len(records), err)
			}
			for i, want := range []string{tc.first, tc.second} {
				record := records[i]
				if err := record.Validate(); err != nil {
					t.Fatalf("chunk %d validation: %v", i, err)
				}
				if record.ChunkIndex != i || !utf8.ValidString(record.Text) || record.Text != want {
					t.Fatalf("chunk %d length = %d, want %d bytes at that index", i, len(record.Text), len(want))
				}
			}
			if records[0].SourceID == records[1].SourceID {
				t.Fatal("chunks share a source ID")
			}
		})
	}
}

// MPT-A03: keep the marker and its count in the same record.
func TestPrepareEvidenceChunkKeepsRedactionMarker(t *testing.T) {
	prefix := strings.Repeat("a", MaxEvidenceBytes-10) + " Bearer "
	records, err := PrepareEvidence(Evidence{
		SourceKind: EvidenceClipboard, CapturedAt: time.Now(),
		Text: prefix + "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
	})
	if err != nil || len(records) != 2 {
		t.Fatalf("PrepareEvidence returned %d records, err = %v", len(records), err)
	}
	if len(records[0].RedactionCounts) != 0 || records[1].RedactionCounts[RedactionAuth] != 1 ||
		records[0].Text != prefix || records[1].Text != "[redacted:auth]" {
		t.Fatal("redaction marker or its count was split across chunks")
	}
}

func TestEvidenceValidationSentinels(t *testing.T) {
	input := Evidence{SourceKind: EvidenceSelection, CapturedAt: time.Now(), Text: " \n"}
	if _, err := PrepareEvidence(input); !errors.Is(err, ErrEvidenceText) {
		t.Fatalf("blank evidence: got %v, want ErrEvidenceText", err)
	}
	input.SourceKind = "unknown"
	if _, err := PrepareEvidence(input); !errors.Is(err, ErrEvidenceSourceKind) {
		t.Fatalf("unknown source: got %v, want ErrEvidenceSourceKind", err)
	}
}
