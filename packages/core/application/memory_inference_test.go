package application

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

type portalInferenceFunc func(context.Context, ports.TermNormalization) ([]string, error)

func (f portalInferenceFunc) NormalizeTerms(ctx context.Context, request ports.TermNormalization) ([]string, error) {
	return f(ctx, request)
}

func TestPortalInferenceMPTA06RoutesOnlyConfirmedSourcesToCloud(t *testing.T) {
	ctx := context.Background()
	var routes []ports.PortalInferenceRoute
	languageModel := portalInferenceFunc(func(_ context.Context, request ports.TermNormalization) ([]string, error) {
		routes = append(routes, request.Route)
		return request.Terms, nil
	})
	router := NewPortalInferenceRouter(languageModel)
	prefs := MemoryPreferences{Enabled: true, CloudSources: []MemorySource{MemorySourceSelection}}
	if _, err := router.NormalizeTerms(ctx, prefs, domain.EvidenceSelection, []string{"Arion"}); err != nil {
		t.Fatal(err)
	}
	prefs.Engine = MemoryEngineCloud
	for _, source := range []domain.EvidenceSourceKind{domain.EvidenceSelection, domain.EvidenceDictation} {
		if _, err := router.NormalizeTerms(ctx, prefs, source, []string{"Arion"}); err != nil {
			t.Fatal(err)
		}
	}
	want := []ports.PortalInferenceRoute{ports.PortalInferenceLocal, ports.PortalInferenceCloud, ports.PortalInferenceLocal}
	if !slices.Equal(routes, want) {
		t.Fatalf("got routes %v, want %v", routes, want)
	}
}

func TestPortalInferenceMPTA06DictationCancelsAndPauses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started := make(chan struct{})
	router := NewPortalInferenceRouter(portalInferenceFunc(func(ctx context.Context, request ports.TermNormalization) ([]string, error) {
		if request.Terms[0] == "First" {
			close(started)
			<-ctx.Done()
		}
		return request.Terms, nil // A response after cancellation must be dropped.
	}))
	prefs := MemoryPreferences{Enabled: true}
	result := make(chan error, 1)
	go func() {
		_, err := router.NormalizeTerms(ctx, prefs, domain.EvidenceSelection, []string{"First"})
		result <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	coordinator, _, _ := setup(t, &fakeRecognizer{}, &fakeTarget{}, Options{})
	coordinator.deps.PortalInference = router
	coordinator.Start()
	defer coordinator.Cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("running task returned %v after dictation started", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	paused, stopWaiting := context.WithTimeout(ctx, 20*time.Millisecond)
	defer stopWaiting()
	if _, err := router.NormalizeTerms(paused, prefs, domain.EvidenceSelection, []string{"Second"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("work started while dictation was active: %v", err)
	}
	coordinator.Cancel()
	if terms, err := router.NormalizeTerms(ctx, prefs, domain.EvidenceSelection, []string{"Second"}); err != nil || !slices.Equal(terms, []string{"Second"}) {
		t.Fatalf("portal work failed to resume: %v, %v", terms, err)
	}
}
