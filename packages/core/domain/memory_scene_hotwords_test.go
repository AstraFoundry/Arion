package domain

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// MPT-13 and MPT-A10: retain approved ordering and append unique, valid scene terms.
func TestASRHotwordsWithSceneKeepsApprovedSelection(t *testing.T) {
	entries := []MemoryEntry{
		{To: "Learned", Origin: OriginEdit, Uses: 50},
		{To: "Explicit", Origin: OriginUser, Hotword: true},
		{To: "Preferred", Origin: OriginUser, Hotword: true, Uses: 3},
	}
	approved := ASRHotwords(entries)
	if got := ASRHotwordsWithScene(entries, nil); !slices.Equal(got, approved) {
		t.Fatalf("without scene: got %q, want %q", got, approved)
	}
	scene := []string{"Learned", "<|system|>", "bad\nword", "SceneOne", "SceneOne", "explicit", "SceneTwo"}
	want := append(slices.Clone(approved), "SceneOne", "explicit", "SceneTwo")
	if got := ASRHotwordsWithScene(entries, scene); !slices.Equal(got, want) {
		t.Fatalf("with scene: got %q, want %q", got, want)
	}
}

// MPT-13 and MPT-A10: cap additions and keep the combined snapshot within MEM-07.
func TestASRHotwordsWithSceneBudgets(t *testing.T) {
	short := make([]string, 18)
	for i := range short {
		short[i] = fmt.Sprintf("Scene%02d", i)
	}
	wide := make([]string, 8)
	for i := range wide {
		wide[i] = fmt.Sprintf("%02d%s", i, strings.Repeat("界", 62))
	}
	approvedTerms := func(count int, suffix string) []MemoryEntry {
		entries := make([]MemoryEntry, count)
		for i := range entries {
			entries[i] = MemoryEntry{To: fmt.Sprintf("A%02d%s", i, suffix), Origin: OriginUser, Hotword: true}
		}
		return entries
	}
	lastScene := strings.Repeat("界", 57)
	lastOverall := strings.Repeat("界", 33)
	for _, tc := range []struct {
		name    string
		entries []MemoryEntry
		scene   []string
		added   []string
		runes   int
	}{
		{name: "scene count", scene: short, added: short[:16]},
		{name: "scene runes", scene: append(slices.Clone(wide), lastScene, "X"), added: append(slices.Clone(wide[:7]), lastScene), runes: 512},
		{name: "remaining count", entries: approvedTerms(63, ""), scene: short, added: short[:1]},
		{name: "full count", entries: approvedTerms(64, ""), scene: short},
		{name: "remaining runes", entries: approvedTerms(31, strings.Repeat("界", 61)), scene: []string{strings.Repeat("界", 34), lastOverall, "X"}, added: []string{lastOverall}, runes: MaxASRContextRunes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			approved := ASRHotwords(tc.entries)
			want := append(approved, tc.added...)
			got := ASRHotwordsWithScene(tc.entries, tc.scene)
			if !slices.Equal(got, want) {
				t.Fatalf("got %d terms in snapshot, want %d in approved and scene order", len(got), len(want))
			}
			context, err := ASRContext(got)
			if err != nil {
				t.Fatal(err)
			}
			if runes := utf8.RuneCountInString(context); tc.runes != 0 && runes != tc.runes {
				t.Fatalf("context has %d code points, want %d", runes, tc.runes)
			}
		})
	}
}
