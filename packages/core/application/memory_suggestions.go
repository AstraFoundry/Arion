package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

// HotwordProvenance records how the user found an explicit vocabulary term.
type HotwordProvenance string

const HotwordFromMemory HotwordProvenance = "memory"

// MemoryHotwordAdder saves an ordinary user-approved hotword with provenance.
type MemoryHotwordAdder func(context.Context, string, HotwordProvenance) error

type MemoryTermQuery struct {
	Recall       ports.MemoryRecallRequest
	Destinations []MemoryDestination
	// LocalScope overrides the recall scope for the local evidence query.
	LocalScope *ports.MemoryScope
}

type SuggestionService struct {
	evidence    ports.EvidenceStore
	suppression ports.SuggestionStore
	gateway     ports.MemoryGateway
	inference   *PortalInferenceRouter
	addHotword  MemoryHotwordAdder
}

func NewSuggestionService(evidence ports.EvidenceStore, suppression ports.SuggestionStore, gateway ports.MemoryGateway, inference *PortalInferenceRouter, add MemoryHotwordAdder) *SuggestionService {
	return &SuggestionService{evidence: evidence, suppression: suppression, gateway: gateway, inference: inference, addHotword: add}
}

// Compute returns deterministic results alongside optional recall or inference
// failures. Callers can display those results and retry the failed work later.
func (s *SuggestionService) Compute(ctx context.Context, prefs MemoryPreferences, query MemoryTermQuery, approved []string) ([]domain.MemoryTermSuggestion, error) {
	if !prefs.Enabled {
		return nil, nil
	}
	suppressed, err := s.suppression.Suppressed(ctx)
	if err != nil {
		return nil, err
	}
	scope := query.Recall.Scope
	if query.LocalScope != nil {
		scope = *query.LocalScope
	}
	local, err := s.evidence.TermStatistics(ctx, scope)
	if err != nil {
		return nil, err
	}
	recalled, recallErr := recallMemoryTerms(ctx, s.gateway, query)
	records := append(slices.Clone(local), recalled...)
	var spellings map[domain.EvidenceSourceKind]map[string]string
	var inferenceErr error
	if s.inference != nil {
		spellings, inferenceErr = s.normalize(ctx, prefs, local)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return domain.SuggestNormalizedMemoryTerms(records, approved, suppressed, spellings), errors.Join(recallErr, inferenceErr)
}

func (s *SuggestionService) normalize(ctx context.Context, prefs MemoryPreferences, records []domain.Evidence) (map[domain.EvidenceSourceKind]map[string]string, error) {
	termsBySource := make(map[domain.EvidenceSourceKind]map[string]bool)
	for _, record := range records {
		terms := termsBySource[record.SourceKind]
		if terms == nil {
			terms = make(map[string]bool)
			termsBySource[record.SourceKind] = terms
		}
		for _, term := range domain.MemoryTermCandidates(record.Text) {
			terms[term] = true
		}
	}
	spellings := make(map[domain.EvidenceSourceKind]map[string]string)
	var failures []error
	for _, source := range MemorySources {
		kind := domain.EvidenceSourceKind(source)
		var terms []string
		for term := range termsBySource[kind] {
			terms = append(terms, term)
		}
		if len(terms) == 0 {
			continue
		}
		slices.Sort(terms)
		proposals, err := s.inference.NormalizeTerms(ctx, prefs, kind, terms)
		if err != nil {
			failures = append(failures, err)
			if errors.Is(err, context.Canceled) {
				break
			}
			continue
		}
		if len(proposals) != len(terms) {
			failures = append(failures, errors.New("invalid_term_normalization_result"))
			continue
		}
		spellings[kind] = make(map[string]string, len(terms))
		for i, term := range terms {
			spellings[kind][term] = proposals[i]
		}
	}
	return spellings, errors.Join(failures...)
}

func (s *SuggestionService) Accept(ctx context.Context, term string) error {
	canonical, err := domain.NormalizeHotword(term)
	if err != nil {
		return err
	}
	return s.addHotword(ctx, canonical, HotwordFromMemory)
}

func (s *SuggestionService) Dismiss(ctx context.Context, term string) error {
	canonical, err := domain.NormalizeHotword(term)
	if err != nil {
		return err
	}
	return s.suppression.Suppress(ctx, canonical)
}

func recallMemoryTerms(ctx context.Context, gateway ports.MemoryGateway, query MemoryTermQuery) ([]domain.Evidence, error) {
	if len(query.Destinations) == 0 {
		return nil, nil
	}
	if gateway == nil || query.Recall.Deadline.IsZero() {
		return nil, errors.New("invalid_memory_recall_request")
	}
	ctx, cancel := context.WithDeadline(ctx, query.Recall.Deadline)
	defer cancel()
	request := query.Recall
	request.VocabularyOnly = true
	request.Query, _ = domain.RedactEvidence(request.Query)
	// Give each gateway the same deadline, then merge in configuration order.
	results := make([][]domain.Evidence, len(query.Destinations))
	failures := make([]error, len(query.Destinations))
	var wg sync.WaitGroup
	for i, destination := range query.Destinations {
		if err := ctx.Err(); err != nil {
			failures[i] = err
			break
		}
		if err := destination.validate(); err != nil {
			failures[i] = err
			continue
		}
		wg.Go(func() {
			recalled, err := gateway.Recall(ctx, destination.Target, request)
			failures[i] = gatewayFailure(ctx, err, ports.MemoryCodeUnreachable)
			if failures[i] == nil {
				results[i] = recalled
			}
		})
	}
	wg.Wait()
	var records []domain.Evidence
	for _, recalled := range results {
		for _, record := range recalled {
			text, _ := domain.RedactEvidence(record.Text)
			if strings.TrimSpace(text) != "" {
				record.Text = text
				records = append(records, record)
			}
		}
	}
	return records, errors.Join(failures...)
}
