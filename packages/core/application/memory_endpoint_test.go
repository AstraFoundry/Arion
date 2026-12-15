package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"arion.local/core/domain/ports"
)

type endpointFunc func(context.Context, ports.EndpointCompletion) (string, error)

func (f endpointFunc) Complete(ctx context.Context, req ports.EndpointCompletion) (string, error) {
	return f(ctx, req)
}

func TestEndpointDictationPreemptsLocalCompletion(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started := make(chan struct{})
	var seen []ports.EndpointMessage
	router := NewPortalInferenceRouter(portalInferenceFunc(func(context.Context, ports.TermNormalization) ([]string, error) {
		t.Fatal("endpoint chat used the portal normalization route")
		return nil, nil
	}))
	router.SetEndpoint(endpointFunc(func(ctx context.Context, req ports.EndpointCompletion) (string, error) {
		if len(seen) == 0 {
			seen = append(seen, req.Messages...)
			close(started)
			<-ctx.Done()
			return "stale", ctx.Err()
		}
		return "local", nil
	}))
	request := ports.EndpointCompletion{Messages: []ports.EndpointMessage{{Role: "user", Content: "hello"}}}
	result := make(chan error, 1)
	go func() {
		_, err := router.CompleteEndpoint(ctx, request)
		result <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	resume := router.BeginDictation()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("running completion returned %v", err)
	}
	paused, stop := context.WithTimeout(ctx, 20*time.Millisecond)
	defer stop()
	if _, err := router.CompleteEndpoint(paused, request); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("completion started during dictation: %v", err)
	}
	resume()
	text, err := router.CompleteEndpoint(ctx, request)
	if err != nil || text != "local" || len(seen) != 1 || seen[0].Content != "hello" {
		t.Fatalf("completion after dictation = %q, %v, seen %v", text, err, seen)
	}
}

func TestEndpointRejectsEmptyCompletion(t *testing.T) {
	router := NewPortalInferenceRouter(portalInferenceFunc(func(context.Context, ports.TermNormalization) ([]string, error) {
		return nil, nil
	}))
	router.SetEndpoint(endpointFunc(func(context.Context, ports.EndpointCompletion) (string, error) {
		t.Fatal("invalid completion reached the worker")
		return "", nil
	}))
	_, err := router.CompleteEndpoint(context.Background(), ports.EndpointCompletion{})
	if !errors.Is(err, errEndpointRequest) {
		t.Fatalf("got %v", err)
	}
}
