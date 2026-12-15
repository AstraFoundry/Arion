package domain

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// EvidenceSourceKind identifies how evidence was captured.
type EvidenceSourceKind string

// AgentRole identifies the speaker in a captured session message.
type AgentRole string

const (
	AgentRoleUser      AgentRole = "user"
	AgentRoleAssistant AgentRole = "assistant"
)

const (
	// EvidenceDictation is text committed by dictation.
	EvidenceDictation EvidenceSourceKind = "dictation"
	// EvidenceSelection is text explicitly saved from a selection.
	EvidenceSelection EvidenceSourceKind = "selection"
	// EvidenceClipboard is text recorded by clipboard history.
	EvidenceClipboard EvidenceSourceKind = "clipboard"
	// EvidenceAgents is a prompt or reply from a local agent session.
	EvidenceAgents EvidenceSourceKind = "agents"
	// EvidenceScreen is text recognized from a window on request.
	EvidenceScreen EvidenceSourceKind = "screen"
	// MaxEvidenceBytes is the maximum UTF-8 size of one evidence chunk.
	MaxEvidenceBytes = 32 * 1024
)

var (
	// ErrEvidenceSourceKind indicates an unknown capture source.
	ErrEvidenceSourceKind = errors.New("invalid_evidence_source_kind")
	// ErrEvidenceCaptureTime indicates a missing capture timestamp.
	ErrEvidenceCaptureTime = errors.New("missing_evidence_capture_time")
	// ErrEvidenceAgentIdentity indicates a missing agent client, session or turn.
	ErrEvidenceAgentIdentity = errors.New("missing_evidence_agent_identity")
	// ErrEvidenceText indicates empty or invalid UTF-8 text.
	ErrEvidenceText = errors.New("invalid_evidence_text")
	// ErrEvidenceHost indicates an invalid hostname or IP address.
	ErrEvidenceHost = errors.New("invalid_evidence_host")
	// ErrEvidenceChunkTooLarge indicates a record exceeds MaxEvidenceBytes.
	ErrEvidenceChunkTooLarge = errors.New("evidence_chunk_too_large")
	// ErrEvidenceRecordIdentity indicates a missing source ID or negative chunk index.
	ErrEvidenceRecordIdentity = errors.New("invalid_evidence_record_identity")
	// ErrEvidenceRedactionCount indicates a negative redaction count.
	ErrEvidenceRedactionCount = errors.New("invalid_evidence_redaction_count")
	// ErrEvidenceRedactionKind indicates an unknown redaction kind.
	ErrEvidenceRedactionKind = errors.New("invalid_evidence_redaction_kind")
)

func (kind EvidenceSourceKind) valid() bool {
	switch kind {
	case EvidenceDictation, EvidenceSelection, EvidenceClipboard, EvidenceAgents, EvidenceScreen:
		return true
	default:
		return false
	}
}

// Evidence holds capture metadata and text for one memory record.
type Evidence struct {
	// SourceKind identifies the capture source.
	SourceKind EvidenceSourceKind
	// SourceID identifies this chunk for storage and delivery deduplication.
	SourceID string
	// AppID is the originating app identifier, when known.
	AppID string
	// AppName is the originating app display name, when known.
	AppName string
	// URLHost is the HTTP(S) host, when known.
	URLHost string
	// Repository is the repository identifier when the capture supplies it.
	Repository string
	// CapturedAt is the capture timestamp.
	CapturedAt time.Time
	// AgentClient identifies the agent client for an agent capture.
	AgentClient string
	// AgentSession identifies the session within that client.
	AgentSession string
	// AgentTurn identifies the prompt or reply within that session.
	AgentTurn string
	// AgentRole preserves the speaker for gateways that ingest conversations.
	AgentRole AgentRole
	// Text is the capture text, redacted by PrepareEvidence for storage.
	Text string
	// RedactionCounts counts the markers in this chunk.
	RedactionCounts RedactionCounts
	// ChunkIndex is the zero-based position within the capture.
	ChunkIndex int
}

func (evidence Evidence) validateCapture() error {
	switch {
	case !evidence.SourceKind.valid():
		return ErrEvidenceSourceKind
	case evidence.CapturedAt.IsZero():
		return ErrEvidenceCaptureTime
	case evidence.SourceKind == EvidenceAgents && (strings.TrimSpace(evidence.AgentClient) == "" || strings.TrimSpace(evidence.AgentSession) == "" || strings.TrimSpace(evidence.AgentTurn) == ""):
		return ErrEvidenceAgentIdentity
	case !utf8.ValidString(evidence.Text) || evidence.Text == "":
		return ErrEvidenceText
	case !validEvidenceHost(evidence.URLHost):
		return ErrEvidenceHost
	}
	return nil
}

func validEvidenceHost(host string) bool {
	if host == "" || validIPv4(host) || validIPv6(host) {
		return true
	}
	for _, char := range host {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) && !strings.ContainsRune(".-", char) {
			return false
		}
	}
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if label == "" || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
	}
	return true
}

// Validate checks an evidence record's metadata, size and redaction counts.
func (evidence Evidence) Validate() error {
	if err := evidence.validateCapture(); err != nil {
		return err
	}
	if len(evidence.Text) > MaxEvidenceBytes {
		return ErrEvidenceChunkTooLarge
	}
	if strings.TrimSpace(evidence.SourceID) == "" || evidence.ChunkIndex < 0 {
		return ErrEvidenceRecordIdentity
	}
	for kind, count := range evidence.RedactionCounts {
		switch kind {
		case RedactionPrivateKey, RedactionAuth, RedactionToken, RedactionURLPassword, RedactionJWT, RedactionCard:
			if count < 0 {
				return ErrEvidenceRedactionCount
			}
		default:
			return ErrEvidenceRedactionKind
		}
	}
	return nil
}

// PrepareEvidence validates a capture, redacts secrets and returns ordered chunks with stable IDs.
func PrepareEvidence(input Evidence) ([]Evidence, error) {
	if err := input.validateCapture(); err != nil {
		return nil, err
	}
	normalized := strings.Join(strings.Fields(input.Text), " ")
	if normalized == "" {
		return nil, ErrEvidenceText
	}
	baseID := evidenceSourceID(input, normalized)
	text, marks := redactEvidence(input.Text)
	var records []Evidence
	for start := 0; start < len(text); {
		end := start + evidenceChunkLength(text[start:])
		for _, mark := range marks {
			if mark.start < end && end < mark.end {
				end = mark.start
				if end == start {
					end = mark.end
				}
				break
			}
			if mark.start >= end {
				break
			}
		}

		record := input
		record.CapturedAt = input.CapturedAt.UTC()
		record.ChunkIndex = len(records)
		record.SourceID = baseID + ":" + strconv.Itoa(record.ChunkIndex)
		record.Text = text[start:end]
		record.RedactionCounts = make(RedactionCounts)
		for len(marks) > 0 && marks[0].end <= end {
			record.RedactionCounts[marks[0].kind]++
			marks = marks[1:]
		}
		records = append(records, record)
		start = end
	}
	return records, nil
}

func evidenceSourceID(input Evidence, normalized string) string {
	var identity string
	if input.SourceKind == EvidenceAgents {
		identity = strconv.Quote(input.AgentClient) + strconv.Quote(input.AgentSession) + strconv.Quote(input.AgentTurn)
	} else {
		app := "id:" + input.AppID
		if input.AppID == "" {
			app = "name:" + input.AppName
		}
		identity = strconv.Quote(input.CapturedAt.UTC().Format(time.DateOnly)) + strconv.Quote(app) + strconv.Quote(normalized)
	}
	return fmt.Sprintf("%s:%x", input.SourceKind, sha256.Sum256([]byte(identity)))
}

func evidenceChunkLength(text string) int {
	if len(text) <= MaxEvidenceBytes {
		return len(text)
	}
	var paragraphEnd, sentenceEnd, runeEnd int
	var blankAfterNewline bool
	for offset, char := range text {
		end := offset + utf8.RuneLen(char)
		if end > MaxEvidenceBytes {
			break
		}
		runeEnd = end
		if char == '\n' {
			if blankAfterNewline {
				paragraphEnd = end
			}
			blankAfterNewline = true
		} else if !unicode.IsSpace(char) {
			blankAfterNewline = false
		}
		switch char {
		case '。', '！', '？':
			sentenceEnd = end
		case '.', '!', '?':
			next, _ := utf8.DecodeRuneInString(text[end:])
			if unicode.IsSpace(next) {
				sentenceEnd = end
			}
		}
	}
	if paragraphEnd > MaxEvidenceBytes/2 {
		return paragraphEnd
	}
	if sentenceEnd > MaxEvidenceBytes/2 {
		return sentenceEnd
	}
	return runeEnd
}
