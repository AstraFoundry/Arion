package domain

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// MPT-12 and MPT-A09: require three distinct records on two UTC days,
// exclude approved and suppressed terms, and report supporting sources.
func TestSuggestMemoryTermsEligibility(t *testing.T) {
	day := time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC)
	local := day.In(time.FixedZone("UTC+1", 3600))
	next := day.Add(time.Hour)
	shared := "周明：\nparseFrame frame_index owner/repository source/evidence.go .gitignore " +
		"ApprovedTerm DismissedTerm [redacted:url_password] <|InvalidToken|> " +
		strings.Repeat("X", MaxHotwordRunes+1) + " \"ab\u200dcd\""
	records := []Evidence{
		{SourceID: "one", CapturedAt: day, SourceKind: EvidenceAgents, Text: shared + " parseFrame sameDay twoRecords"},
		{SourceID: "two", CapturedAt: local, SourceKind: EvidenceAgents, Text: shared + " sameDay"},
		{SourceID: "three", CapturedAt: day, SourceKind: EvidenceAgents, Text: "sameDay"},
		{SourceID: "four", CapturedAt: next, SourceKind: EvidenceScreen, Text: shared + " twoRecords"},
		{SourceID: "four", CapturedAt: next, SourceKind: EvidenceScreen, Text: shared + " twoRecords"},
		{SourceID: "five", CapturedAt: next, SourceKind: EvidenceClipboard, Text: "parseFrame"},
	}
	got := SuggestMemoryTerms(records, []string{" ApprovedTerm "}, []string{"DismissedTerm"})
	var terms []string
	for _, suggestion := range got {
		terms = append(terms, suggestion.Term)
		sources, count := []EvidenceSourceKind{EvidenceAgents, EvidenceScreen}, 3
		if suggestion.Term == "parseFrame" {
			sources, count = []EvidenceSourceKind{EvidenceAgents, EvidenceClipboard, EvidenceScreen}, 4
		}
		if suggestion.Count != count || !reflect.DeepEqual(suggestion.Sources, sources) {
			t.Errorf("%q support = %d from %v; want %d from %v", suggestion.Term, suggestion.Count, suggestion.Sources, count, sources)
		}
	}
	want := []string{"parseFrame", ".gitignore", "evidence.go", "frame_index", "owner/repository", "repository", "source/evidence.go", "周明"}
	if !reflect.DeepEqual(terms, want) {
		t.Fatalf("terms = %q; want %q", terms, want)
	}
}

// MPT-12 and MPT-A09: retain the 20 most frequent candidates with stable ties.
func TestSuggestMemoryTermsRankingAndLimit(t *testing.T) {
	var terms []string
	for i := 24; i >= 0; i-- {
		terms = append(terms, fmt.Sprintf("term_%02d", i))
	}
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var records []Evidence
	for i := range 3 {
		records = append(records, Evidence{SourceID: fmt.Sprint(i), SourceKind: EvidenceDictation, CapturedAt: day.AddDate(0, 0, i), Text: strings.Join(terms, " ")})
	}
	records = append(records, Evidence{SourceID: "extra", SourceKind: EvidenceSelection, CapturedAt: day, Text: "term_24"})
	got := SuggestMemoryTerms(records, nil, nil)
	if len(got) != 20 {
		t.Fatalf("got %d terms, want 20", len(got))
	}
	if got[0].Term != "term_24" || got[0].Count != 4 {
		t.Fatalf("first suggestion = %+v; want term_24 with count 4", got[0])
	}
	for i, suggestion := range got[1:] {
		if want := fmt.Sprintf("term_%02d", i); suggestion.Term != want || suggestion.Count != 3 {
			t.Errorf("suggestion %d = %+v; want %s with count 3", i+1, suggestion, want)
		}
	}
}

func TestMemoryNormalizationPreservesNamesAndVersions(t *testing.T) {
	var records []Evidence
	for i := range 3 {
		records = append(records, Evidence{SourceKind: EvidenceDictation, SourceID: fmt.Sprint(i), CapturedAt: time.Unix(int64(i)*86400, 0), Text: "Nowledge ToolV2 Arion-CORE"})
	}
	got := SuggestNormalizedMemoryTerms(records, nil, nil, map[EvidenceSourceKind]map[string]string{EvidenceDictation: {"Nowledge": "Knowledge", "ToolV2": "ToolV3", "Arion-CORE": "ArionCore"}})
	if len(got) != 3 || got[0].Term != "ArionCore" || got[1].Term != "Nowledge" || got[2].Term != "ToolV2" {
		t.Fatalf("unsafe spelling merge: %v", got)
	}
}
