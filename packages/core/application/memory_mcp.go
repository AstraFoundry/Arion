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
	MCPTextBytes       = 2 * 1024
	mcpRecallBudget    = 14 * time.Second
	mcpResponseReserve = 50 * time.Millisecond
	mcpProbeAfter      = 1250 * time.Millisecond
	mcpProbeBudget     = 500 * time.Millisecond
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
		if reserved := until.Add(-min(time.Until(until)/10, mcpResponseReserve)); reserved.Before(deadline) {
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
	// Keep a slow search alive through the caller's budget. With a long
	// deadline and one useful reply, check the other endpoint for a stall.
	// A probe must never block collection of the search result.
	ordered := make([]response, len(selected))
	var first error
	var stalled <-chan struct{}
collect:
	for n := range selected {
		select {
		case reply := <-replies:
			ordered[reply.index] = reply
			if n == 0 && len(selected) == 2 && reply.err == nil && len(reply.items) != 0 && time.Until(deadline) > 2*time.Second {
				stalled = mcpWatchPeer(work, gateway, selected[1-reply.index].Target)
			}
		case <-stalled:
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
	// Reserve a slot for each successful gateway's highest ranked hit.
	// A prepared context can have no timestamp and otherwise sort last.
	var heads, rest []domain.Evidence
	for _, reply := range ordered {
		if reply.err != nil {
			if first == nil {
				first = reply.err
			}
			continue
		}
		if len(reply.items) > 0 {
			heads = append(heads, reply.items[0])
			rest = append(rest, reply.items[1:]...)
		}
	}
	if len(heads)+len(rest) > MCPResultLimit {
		sortMCPRecords(rest)
		rest = rest[:max(0, MCPResultLimit-len(heads))]
	}
	records := append(heads, rest...)
	if len(records) == 0 && first != nil {
		return nil, first
	}
	return mcpRecords(records), nil
}

func mcpWatchPeer(ctx context.Context, gateway ports.MemoryGateway, target ports.MemoryTarget) <-chan struct{} {
	stalled := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(mcpProbeAfter):
		}
		probe, cancel := context.WithTimeout(ctx, mcpProbeBudget)
		defer cancel()
		if err := gateway.Health(probe, target); err != nil && ctx.Err() == nil {
			close(stalled)
		}
	}()
	return stalled
}

func mcpQuery(query string) (string, error) {
	text, _ := domain.RedactEvidence(strings.TrimSpace(query))
	if text == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", ErrMCPRequest
	}
	return text, nil
}

func sortMCPRecords(records []domain.Evidence) {
	slices.SortStableFunc(records, func(a, b domain.Evidence) int {
		if c := b.CapturedAt.Compare(a.CapturedAt); c != 0 {
			return c
		}
		return strings.Compare(a.SourceID, b.SourceID)
	})
}

func mcpRecords(records []domain.Evidence) []MCPRecord {
	sortMCPRecords(records)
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
