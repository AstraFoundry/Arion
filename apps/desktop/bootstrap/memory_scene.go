package bootstrap

import (
	"context"
	"errors"
	"slices"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/ui/shared/runtime"
)

type sceneUse struct {
	scope ports.MemoryScope
	terms []string
}

func (a *App) watchMemoryFocus() {
	m := a.portal
	if m == nil || m.focusWatch {
		return
	}
	m.focusWatch = true
	startFrontAppWatch(func() {
		go func() {
			scope, known := a.memoryFocus()
			a.post(func() { a.noteMemoryFocus(scope, known) })
		}()
	})
}

func (a *App) noteMemoryFocus(scope ports.MemoryScope, known bool) {
	m := a.portal
	if m == nil {
		return
	}
	if !known {
		scope = ports.MemoryScope{}
	}
	if m.focusSet && m.focus == scope && m.focusKnown == known {
		return
	}
	changed := m.focusSet
	m.focus, m.focusKnown, m.focusSet = scope, known, true
	a.snapshot.Lock()
	a.sceneScope = scope
	a.snapshot.Unlock()
	if changed {
		a.invalidateScreenCapture()
	}
	if known && scope.AppID != "" {
		a.refreshSceneTerms(scope)
	}
}

func (a *App) refreshSceneTerms(scope ports.MemoryScope) {
	m := a.portal
	prefs := a.state.Preferences.Memory
	if m == nil || m.scenes == nil || !prefs.Enabled || !prefs.SceneHotwords || slices.Contains(prefs.ExcludedApps, scope.AppID) {
		return
	}
	query := application.MemoryTermQuery{
		Recall:       ports.MemoryRecallRequest{Scope: scope, Deadline: time.Now().Add(2 * time.Second)},
		Destinations: a.memoryDestinations(),
	}
	result := m.scenes.Refresh(m.processing, prefs, query)
	go func() {
		err := <-result
		if err != nil && !errors.Is(err, context.Canceled) {
			a.recordMemoryFailure("suggest", "", "", err)
		}
	}()
}

func (a *App) sceneHotwords(approved []string) []string {
	a.snapshot.Lock()
	entries := append([]domain.MemoryEntry(nil), a.hotwordEntries...)
	prefs := a.prefs.Memory
	scope := a.sceneScope
	var cache *application.SceneTermCache
	if a.portal != nil {
		cache = a.portal.scenes
	}
	a.snapshot.Unlock()
	if cache == nil || !prefs.Enabled || !prefs.SceneHotwords || scope.AppID == "" {
		return approved
	}
	merged := domain.ASRHotwordsWithScene(entries, cache.Lookup(prefs, scope))
	a.rememberSceneUse(scope, approved, merged)
	return merged
}

func (a *App) rememberSceneUse(scope ports.MemoryScope, approved, merged []string) {
	seen := make(map[string]bool, len(approved))
	for _, term := range approved {
		seen[term] = true
	}
	var terms []string
	for _, term := range merged {
		if !seen[term] {
			terms = append(terms, term)
		}
	}
	a.sceneMu.Lock()
	if a.sceneActive.scope.AppID != "" || len(a.sceneActive.terms) > 0 {
		a.scenePending = a.sceneActive
		a.sceneDisplaced = true
	}
	a.sceneActive = sceneUse{scope: scope, terms: terms}
	a.sceneMu.Unlock()
}

func (a *App) noteSceneCorrection(report application.EditReport) {
	if a.portal == nil || a.portal.scenes == nil || len(report.Outcome.Pairs) == 0 {
		return
	}
	a.sceneMu.Lock()
	use := a.sceneActive
	if report.Settlement == application.SettleNext && a.sceneDisplaced {
		use = a.scenePending
		a.sceneDisplaced = false
	}
	cache := a.portal.scenes
	a.sceneMu.Unlock()
	for _, pair := range report.Outcome.Pairs {
		if pair.From == "" || pair.From == pair.To || !slices.Contains(use.terms, pair.From) {
			continue
		}
		if err := cache.CorrectAway(use.scope, pair.From); err != nil {
			a.recordMemoryFailure("suggest", "", "", memoryFailure(runtime.MemoryCodeInvalidTerm))
		}
	}
}
