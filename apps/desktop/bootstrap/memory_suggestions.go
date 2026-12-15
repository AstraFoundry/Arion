package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/ui/shared/runtime"
)

func (a *App) scheduleMemorySuggestions() {
	m := a.portal
	prefs := a.state.Preferences.Memory
	if m.suggestions == nil || !prefs.Enabled || a.state.Memory.Store.Deleting {
		return
	}
	if m.suggesting {
		m.suggestAgain = true
		return
	}
	m.suggesting = true
	m.lastSuggestions = time.Now()
	ctx := m.processing
	var approved []string
	for _, entry := range a.state.Vocabulary {
		approved = append(approved, entry.To)
	}
	query := application.MemoryTermQuery{LocalScope: &ports.MemoryScope{}}
	if scope := m.scope; scope.AppID != "" && prefs.SourceOn(application.MemorySourceDictation) && !slices.Contains(prefs.ExcludedApps, scope.AppID) {
		query.Recall = ports.MemoryRecallRequest{Scope: scope, Deadline: time.Now().Add(2 * time.Second)}
		for _, dest := range a.memoryDestinations() {
			if slices.Contains(dest.Policy.AllowedSources, domain.EvidenceDictation) {
				query.Destinations = append(query.Destinations, dest)
			}
		}
	}
	go func() {
		terms, err := m.suggestions.Compute(ctx, prefs, query, approved)
		a.recordMemoryFailure("suggest", "", "", err)
		var suggestions []runtime.MemorySuggestion
		for _, term := range terms {
			key, _ := domain.NormalizeHotword(term.Term)
			digest := sha256.Sum256([]byte(key))
			suggestion := runtime.MemorySuggestion{ID: hex.EncodeToString(digest[:]), Term: term.Term, Count: term.Count}
			for _, source := range term.Sources {
				suggestion.Sources = append(suggestion.Sources, runtime.MemorySource(source))
			}
			suggestions = append(suggestions, suggestion)
		}
		a.post(func() {
			m.suggesting = false
			if ctx.Err() == nil {
				a.state.Memory.Suggestions = slices.DeleteFunc(suggestions, func(s runtime.MemorySuggestion) bool {
					return slices.ContainsFunc(a.state.Vocabulary, func(v runtime.Replacement) bool { return v.To == s.Term })
				})
			}
			if m.suggestAgain {
				m.suggestAgain = false
				a.scheduleMemorySuggestions()
			}
		})
	}()
}

func (a *App) memorySuggestion(id string) (runtime.MemorySuggestion, bool) {
	m := a.portal
	if m == nil || m.suggestions == nil || !a.state.Preferences.Memory.Enabled || a.state.Memory.Store.Deleting {
		return runtime.MemorySuggestion{}, false
	}
	for _, suggestion := range a.state.Memory.Suggestions {
		if suggestion.ID == id {
			return suggestion, true
		}
	}
	return runtime.MemorySuggestion{}, false
}

func (a *App) removeMemorySuggestion(id string) {
	var remaining []runtime.MemorySuggestion
	for _, suggestion := range a.state.Memory.Suggestions {
		if suggestion.ID != id {
			remaining = append(remaining, suggestion)
		}
	}
	a.state.Memory.Suggestions = remaining
}

func (x actions) acceptMemorySuggestion(id string) error {
	a := x.a
	suggestion, ok := a.memorySuggestion(id)
	if !ok {
		a.recordMemoryFailure("accept", "", "", memoryFailure(runtime.MemoryCodeInvalidTerm))
		return runtime.ErrVocabularyInvalid
	}
	err := a.portal.suggestions.Accept(a.portal.ctx, suggestion.Term)
	if errors.Is(err, domain.ErrInvalidHotword) || errors.Is(err, runtime.ErrVocabularyInvalid) {
		a.recordMemoryFailure("accept", "", "", memoryFailure(runtime.MemoryCodeInvalidTerm))
		return runtime.ErrVocabularyInvalid
	}
	if err != nil {
		a.recordMemoryFailure("accept", "", "", err)
		return err
	}
	a.removeMemorySuggestion(id)
	return nil
}

func (x actions) addMemoryHotword(ctx context.Context, term string, provenance application.HotwordProvenance) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return x.addHotword(term, string(provenance))
}

func (a *App) dismissMemorySuggestion(id string) {
	suggestion, ok := a.memorySuggestion(id)
	if !ok {
		a.recordMemoryFailure("dismiss", "", "", memoryFailure(runtime.MemoryCodeInvalidTerm))
		return
	}
	m := a.portal
	go func() {
		err := m.suggestions.Dismiss(m.ctx, suggestion.Term)
		a.recordMemoryFailure("dismiss", "", "", err)
		if err == nil {
			a.post(func() {
				a.removeMemorySuggestion(id)
				a.resetMemoryProcessing()
				a.scheduleMemorySuggestions()
			})
		}
	}()
}
