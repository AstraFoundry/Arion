package nowledge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/internal/contracttest"
)

func TestOverlappingSearchKeepsCallerDeadlinesAndConnectionIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls, stopped atomic.Int32
		release := make(chan struct{})
		client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			select {
			case <-r.Context().Done():
				stopped.Add(1)
			case <-release:
				fmt.Fprint(w, `[{"memory":{"id":"one","content":"Placeholder memory"}}]`)
			}
		}))
		gateway := New(client, testResolve, nil, "")
		target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "first"}
		request := ports.MemoryRecallRequest{Query: "sample"}
		short := request
		short.Deadline = time.Now().Add(time.Second)
		expired := make(chan error, 1)
		go func() { _, err := gateway.Recall(t.Context(), target, short); expired <- err }()
		synctest.Wait()
		success := make(chan error, 1)
		go func() {
			rs, err := gateway.Recall(t.Context(), target, request)
			if len(rs) != 1 {
				t.Errorf("got %d results", len(rs))
			}
			success <- err
		}()
		other := target
		other.ID = "second"
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() { _, _ = gateway.Recall(ctx, other, request) }()
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatalf("started %d searches", calls.Load())
		}
		cancel()
		if err := <-expired; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("short deadline = %v", err)
		}
		synctest.Wait()
		if stopped.Load() != 1 {
			t.Errorf("stopped %d searches", stopped.Load())
		}
		close(release)
		if err := <-success; err != nil {
			t.Fatal(err)
		}
		if _, err := gateway.Recall(t.Context(), target, request); err != nil || calls.Load() != 3 {
			t.Fatalf("fresh search = %v, calls = %d", err, calls.Load())
		}
	})
}

func TestVocabularyExcludesGeneratedLibraryProseOnly(t *testing.T) {
	client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[{"memory":{"id":"one","source":"library:source-id","content":"GeneratedTranslation"}},{"memory":{"id":"two","source":"manual","content":"ExampleAPI"}}]`)
	}))
	g := New(client, testResolve, nil, "")
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "test"}
	terms, err := g.Recall(t.Context(), target, ports.MemoryRecallRequest{VocabularyOnly: true})
	if err != nil || len(terms) != 1 || terms[0].Text != "ExampleAPI" {
		t.Fatalf("vocabulary evidence = %v, %v", terms, err)
	}
	all, err := g.Recall(t.Context(), target, ports.MemoryRecallRequest{})
	if err != nil || len(all) != 2 || all[0].Text != "GeneratedTranslation" {
		t.Fatalf("agent evidence = %v, %v", all, err)
	}
}
