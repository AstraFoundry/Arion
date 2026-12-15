package application

import (
	"context"
	"slices"
	"sync"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

const (
	sceneTermTTL       = 10 * time.Minute
	sceneCorrectionTTL = 7 * 24 * time.Hour
)

type sceneTermSet struct {
	terms     []string
	expiresAt time.Time
	pending   bool
}

// SceneTermCache holds ephemeral terms and corrected-away exclusions per scope.
type SceneTermCache struct {
	store   ports.EvidenceStore
	gateway ports.MemoryGateway
	clock   ports.Clock
	mu      sync.RWMutex
	scenes  map[ports.MemoryScope]sceneTermSet
	exclude map[ports.MemoryScope]map[string]time.Time
}

func NewSceneTermCache(store ports.EvidenceStore, gateway ports.MemoryGateway, clock ports.Clock) *SceneTermCache {
	return &SceneTermCache{
		store: store, gateway: gateway, clock: clock,
		scenes: make(map[ports.MemoryScope]sceneTermSet), exclude: make(map[ports.MemoryScope]map[string]time.Time),
	}
}

// Refresh starts a background cache fill on focus change. The buffered result
// reports the computation error. A warm or pending scope closes the result
// immediately. The caller cancels ctx when permission to process is revoked.
func (c *SceneTermCache) Refresh(ctx context.Context, prefs MemoryPreferences, query MemoryTermQuery) <-chan error {
	result := make(chan error, 1)
	scope := query.Recall.Scope
	if !sceneEnabled(prefs, scope) || !c.begin(scope) {
		close(result)
		return result
	}
	query.Destinations = slices.Clone(query.Destinations)
	go func() {
		defer close(result)
		records, err := c.store.TermStatistics(ctx, scope)
		if err != nil {
			c.complete(scope, nil, false)
			result <- err
			return
		}
		recalled, err := recallMemoryTerms(ctx, c.gateway, query)
		terms := sceneCandidates(append(slices.Clone(records), recalled...))
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		c.complete(scope, terms, ctx.Err() == nil)
		result <- err
	}()
	return result
}

func sceneEnabled(prefs MemoryPreferences, scope ports.MemoryScope) bool {
	return prefs.Enabled && prefs.SceneHotwords && scope.AppID != "" &&
		!slices.Contains(prefs.ExcludedApps, scope.AppID)
}

func (c *SceneTermCache) begin(scope ports.MemoryScope) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock.Now()
	for key, scene := range c.scenes {
		if !scene.pending && !now.Before(scene.expiresAt) {
			delete(c.scenes, key)
		}
	}
	for key, terms := range c.exclude {
		for term, expiry := range terms {
			if !now.Before(expiry) {
				delete(terms, term)
			}
		}
		if len(terms) == 0 {
			delete(c.exclude, key)
		}
	}
	if _, exists := c.scenes[scope]; exists {
		return false
	}
	c.scenes[scope] = sceneTermSet{pending: true}
	return true
}

func (c *SceneTermCache) complete(scope ports.MemoryScope, terms []string, valid bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !valid {
		delete(c.scenes, scope)
		return
	}
	c.scenes[scope] = sceneTermSet{terms: terms, expiresAt: c.clock.Now().Add(sceneTermTTL)}
}

func sceneCandidates(records []domain.Evidence) []string {
	var terms []string
	seen := make(map[string]bool)
	for _, record := range records {
		for _, term := range domain.MemoryTermCandidates(record.Text) {
			if !seen[term] {
				seen[term] = true
				terms = append(terms, term)
			}
		}
	}
	return terms
}

// Lookup returns cached scene terms without waiting for work or a cache
// update. Results can be passed to domain.ASRHotwordsWithScene.
func (c *SceneTermCache) Lookup(prefs MemoryPreferences, scope ports.MemoryScope) []string {
	if !sceneEnabled(prefs, scope) || !c.mu.TryRLock() {
		return nil
	}
	defer c.mu.RUnlock()
	now := c.clock.Now()
	scene := c.scenes[scope]
	if !now.Before(scene.expiresAt) {
		return nil
	}
	excluded := c.exclude[scope]
	var terms []string
	for _, term := range scene.terms {
		if !now.Before(excluded[term]) {
			terms = append(terms, term)
		}
	}
	return terms
}

func (c *SceneTermCache) Snapshot(prefs MemoryPreferences, scope ports.MemoryScope, approved []domain.MemoryEntry) []string {
	return domain.ASRHotwordsWithScene(approved, c.Lookup(prefs, scope))
}

// CorrectAway excludes a term the user corrected in this scope, even after
// the cached term set is recomputed.
func (c *SceneTermCache) CorrectAway(scope ports.MemoryScope, term string) error {
	term, err := domain.NormalizeHotword(term)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.exclude[scope] == nil {
		c.exclude[scope] = make(map[string]time.Time)
	}
	c.exclude[scope][term] = c.clock.Now().Add(sceneCorrectionTTL)
	return nil
}
