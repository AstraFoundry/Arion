package nowledge

import (
	"context"
	"slices"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

type searchKey struct {
	target         ports.MemoryTarget
	conn           Connection
	query          string
	vocabularyOnly bool
}

type searchCall struct {
	cancel  context.CancelFunc
	done    chan struct{}
	waiting int
	result  []domain.Evidence
	err     error
}

// Share only overlapping searches on the same authenticated connection.
// Each caller keeps its own deadline. Cancel the HTTP request as soon as
// nobody needs it, and never reuse a completed result.
func (g *Gateway) sharedSearch(ctx context.Context, key searchKey) ([]domain.Evidence, error) {
	g.mu.Lock()
	call := g.searches[key]
	if call == nil {
		if g.searches == nil {
			g.searches = make(map[searchKey]*searchCall)
		}
		work, cancel := context.WithCancel(context.WithoutCancel(ctx))
		call = &searchCall{cancel: cancel, done: make(chan struct{})}
		g.searches[key] = call
		go func() {
			defer cancel()
			call.result, call.err = g.search(work, key)
			g.mu.Lock()
			if g.searches[key] == call {
				delete(g.searches, key)
			}
			close(call.done)
			g.mu.Unlock()
		}()
	}
	call.waiting++
	g.mu.Unlock()
	select {
	case <-ctx.Done():
		g.mu.Lock()
		call.waiting--
		if call.waiting == 0 && g.searches[key] == call {
			delete(g.searches, key)
			call.cancel()
		}
		g.mu.Unlock()
		return nil, ctx.Err()
	case <-call.done:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return slices.Clone(call.result), call.err
	}
}
