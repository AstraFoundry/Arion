package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

const (
	// MCPResultLimit is the most evidence one read tool returns.
	MCPResultLimit = 20
	// MCPTextBytes is the most text one result carries.
	MCPTextBytes    = 2 * 1024
	mcpRecallBudget = 14 * time.Second
	mcpPeerGrace    = 500 * time.Millisecond
)

var (
	// ErrPortalOff refuses a read while the memory portal is off.
	ErrPortalOff = errors.New("OFF")
	// ErrMCPRequest is an empty or invalid read query.
	ErrMCPRequest = errors.New("BAD_REQUEST")
)

// MCPQuery is one read-only search or recall. Target empty recalls every
// connected gateway. Text fields are untrusted and are redacted before use.
type MCPQuery struct {
	Query  string
	Scope  ports.MemoryScope
	Target string
}

// MCPRecord is redacted evidence safe to return to a local agent.
type MCPRecord struct {
	SourceKind string    `json:"sourceKind"`
	SourceID   string    `json:"sourceId"`
	AppID      string    `json:"appId,omitempty"`
	Host       string    `json:"host,omitempty"`
	Repository string    `json:"repository,omitempty"`
	CapturedAt time.Time `json:"capturedAt"`
	Text       string    `json:"text"`
}

// SearchEvidence reads the local store. It never writes.
func SearchEvidence(ctx context.Context, prefs MemoryPreferences, store ports.EvidenceStore, query MCPQuery) ([]MCPRecord, error) {
	if !prefs.Enabled {
		return nil, ErrPortalOff
	}
	if store == nil {
		return nil, ErrPortalOff
	}
	text, err := mcpQuery(query.Query)
	if err != nil {
		return nil, err
	}
	records, err := store.Search(ctx, ports.MemorySearch{Scope: query.Scope, Query: text, Limit: MCPResultLimit})
	if err != nil {
		return nil, err
	}
	return mcpRecords(records), nil
}

// RecallEvidence asks connected gateways. A failed target contributes nothing
// and is not retried. When every asked target fails, the first failure is
// returned so an empty result is not confused with a miss.
func RecallEvidence(ctx context.Context, prefs MemoryPreferences, gateway ports.MemoryGateway, targets []MemoryDestination, query MCPQuery) ([]MCPRecord, error) {
	if !prefs.Enabled {
		return nil, ErrPortalOff
	}
	text, err := mcpQuery(query.Query)
	if err != nil {
		return nil, err
	}
	selected := make([]MemoryDestination, 0, len(targets))
	for _, destination := range targets {
		if query.Target != "" && string(destination.Target.Kind) != query.Target && destination.Target.ID != query.Target {
			continue
		}
		selected = append(selected, destination)
	}
	if len(selected) == 0 || gateway == nil {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Reserve time for redaction and the local socket response, even when
	// the caller supplies a shorter deadline than the app's transport.
	deadline := time.Now().Add(mcpRecallBudget)
	if until, ok := ctx.Deadline(); ok {
		if reserved := until.Add(-time.Until(until) / 10); reserved.Before(deadline) {
			deadline = reserved
		}
	}
	work, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	type response struct {
		index int
		items []domain.Evidence
		err   error
	}
	replies := make(chan response, len(selected))
	request := ports.MemoryRecallRequest{Scope: query.Scope, Query: text, Deadline: deadline, MaxTextBytes: MCPTextBytes}
	for i, destination := range selected {
		go func() {
			items, err := gateway.Recall(work, destination.Target, request)
			replies <- response{i, items, err}
		}()
	}
	// An empty response must not shorten a peer's opportunity to find a hit.
	ordered := make([]response, len(selected))
	var grace <-chan time.Time
	var first error
collect:
	for range selected {
		select {
		case reply := <-replies:
			ordered[reply.index] = reply
			if reply.err == nil && len(reply.items) > 0 && grace == nil && len(selected) > 1 {
				grace = time.After(mcpPeerGrace)
			}
		case <-grace:
			break collect
		case <-work.Done():
			first = work.Err()
			break collect
		}
	}
	cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var records []domain.Evidence
	for _, reply := range ordered {
		if reply.err != nil {
			if first == nil {
				first = reply.err
			}
			continue
		}
		records = append(records, reply.items...)
	}
	if len(records) == 0 && first != nil {
		return nil, first
	}
	return mcpRecords(records), nil
}

func mcpQuery(query string) (string, error) {
	text, _ := domain.RedactEvidence(strings.TrimSpace(query))
	if text == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", ErrMCPRequest
	}
	return text, nil
}

func mcpRecords(records []domain.Evidence) []MCPRecord {
	slices.SortStableFunc(records, func(a, b domain.Evidence) int {
		if c := b.CapturedAt.Compare(a.CapturedAt); c != 0 {
			return c
		}
		return strings.Compare(a.SourceID, b.SourceID)
	})
	if len(records) > MCPResultLimit {
		records = records[:MCPResultLimit]
	}
	out := make([]MCPRecord, 0, len(records))
	for _, record := range records {
		text, _ := domain.RedactEvidence(record.Text)
		text = clipMCPText(text)
		if strings.TrimSpace(text) == "" {
			continue
		}
		out = append(out, MCPRecord{
			SourceKind: string(record.SourceKind), SourceID: record.SourceID,
			AppID: record.AppID, Host: record.URLHost, Repository: record.Repository,
			CapturedAt: record.CapturedAt, Text: text,
		})
	}
	return out
}

func clipMCPText(text string) string {
	if len(text) <= MCPTextBytes {
		return text
	}
	cut := MCPTextBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
