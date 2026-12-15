package domain

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

const maxMemoryTermSuggestions = 20

var (
	memoryTechnicalToken = regexp.MustCompile(`[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*`)
	memoryTermMarkers    = regexp.MustCompile(`(?s)\[redacted:[a-z_]+\]|<\|.*?\|>`)
)

// MemoryTermSuggestion describes a spelling and the evidence that supports it.
type MemoryTermSuggestion struct {
	// Term is the candidate's canonical spelling.
	Term string
	// Count is the number of distinct records containing the term.
	Count int
	// Sources lists the distinct supporting source kinds in lexical order.
	Sources []EvidenceSourceKind
}

// SuggestMemoryTerms ranks candidates from prepared evidence, including recall
// supplied with stable record IDs and capture times. Approved and suppressed
// spellings use exact matching after hotword normalization. Frequency ties
// are broken by spelling.
func SuggestMemoryTerms(records []Evidence, approved, suppressed []string) []MemoryTermSuggestion {
	return SuggestNormalizedMemoryTerms(records, approved, suppressed, nil)
}

// SuggestNormalizedMemoryTerms applies source-specific spelling proposals
// before counting. Variants merged within a record count only once.
func SuggestNormalizedMemoryTerms(records []Evidence, approved, suppressed []string, spellings map[EvidenceSourceKind]map[string]string) []MemoryTermSuggestion {
	excluded := make(map[string]bool)
	for _, list := range [][]string{approved, suppressed} {
		for _, text := range list {
			if term, err := NormalizeHotword(text); err == nil {
				excluded[term] = true
			}
		}
	}
	type support struct {
		count    int
		firstDay string
		multiDay bool
		sources  map[EvidenceSourceKind]bool
	}
	seen := make(map[string]bool)
	byTerm := make(map[string]*support)
	for _, record := range records {
		if strings.TrimSpace(record.SourceID) == "" || record.CapturedAt.IsZero() || !record.SourceKind.valid() || seen[record.SourceID] {
			continue
		}
		seen[record.SourceID] = true
		day := record.CapturedAt.UTC().Format(time.DateOnly)
		counted := make(map[string]bool)
		for term := range memoryTermCandidates(record.Text) {
			if excluded[term] {
				continue
			}
			if proposal, ok := spellings[record.SourceKind][term]; ok {
				redacted, _ := RedactEvidence(proposal)
				if canonical, err := NormalizeHotword(proposal); err == nil &&
					redacted == proposal && !memoryTermMarkers.MatchString(proposal) && sameSpelling(term, canonical) {
					term = canonical
				}
			}
			if excluded[term] || counted[term] {
				continue
			}
			counted[term] = true
			match := byTerm[term]
			if match == nil {
				match = &support{firstDay: day, sources: make(map[EvidenceSourceKind]bool)}
				byTerm[term] = match
			}
			match.count++
			match.multiDay = match.multiDay || day != match.firstDay
			match.sources[record.SourceKind] = true
		}
	}
	var suggestions []MemoryTermSuggestion
	for term, match := range byTerm {
		if match.count < 3 || !match.multiDay {
			continue
		}
		suggestion := MemoryTermSuggestion{Term: term, Count: match.count}
		for source := range match.sources {
			suggestion.Sources = append(suggestion.Sources, source)
		}
		sort.Slice(suggestion.Sources, func(i, j int) bool { return suggestion.Sources[i] < suggestion.Sources[j] })
		suggestions = append(suggestions, suggestion)
	}
	sort.Slice(suggestions, func(i, j int) bool {
		if suggestions[i].Count != suggestions[j].Count {
			return suggestions[i].Count > suggestions[j].Count
		}
		return suggestions[i].Term < suggestions[j].Term
	})
	return suggestions[:min(len(suggestions), maxMemoryTermSuggestions)]
}

// MemoryTermCandidates extracts deterministic hotword candidates, in lexical order.
func MemoryTermCandidates(text string) []string {
	var terms []string
	for term := range memoryTermCandidates(text) {
		terms = append(terms, term)
	}
	sort.Strings(terms)
	return terms
}

func memoryTermCandidates(text string) map[string]bool {
	text = memoryTermMarkers.ReplaceAllString(text, " ")
	candidates := make(map[string]bool)
	add := func(text string) {
		if term, err := NormalizeHotword(text); err == nil {
			candidates[term] = true
		}
	}
	for _, term := range ContextTerms(RewriteContext{Screen: text}, "") {
		add(term)
	}
	// The rewrite context cap does not limit technical candidates in evidence.
	for _, token := range memoryTechnicalToken.FindAllString(text, -1) {
		term := strings.TrimRight(token, ".-")
		if len(term) < 3 || !strings.ContainsAny(term, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") || !markedLatin(term) {
			continue
		}
		add(term)
		if slash := strings.LastIndexByte(term, '/'); slash >= 0 {
			add(term[slash+1:])
		}
	}
	return candidates
}

// Let normalization combine casing and word separators, but never invent
// letters, change a version number or rewrite a name into a different word.
func sameSpelling(term, proposal string) bool {
	fold := func(value string) string {
		return strings.Map(func(r rune) rune {
			switch r {
			case ' ', '-', '_':
				return -1
			}
			return r
		}, value)
	}
	return strings.EqualFold(fold(term), fold(proposal))
}
