package bootstrap

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/cloudpolish"
)

// CLD-A07: the coordinator still owns the only validation and commit.
func TestNetworkRewriteFallback(t *testing.T) {
	req := ports.RewriteRequest{Text: "original", Scene: "chat", TargetLanguage: "en", Terms: []string{"Arion"}, Context: domain.RewriteContext{Before: "sample"}}
	for _, tc := range []struct {
		reason   string
		cause    error
		fallback bool
	}{
		{domain.ReasonCloudConnection, errors.New("offline"), true},
		{domain.ReasonCloudTimeout, context.DeadlineExceeded, true},
		{domain.ReasonCloudTokenNetwork, &url.Error{Op: "POST", Err: errors.New("offline")}, true},
		{domain.ReasonCloudTokenNetwork, errors.New("HTTP 429"), false},
		{domain.ReasonCloudConnection, context.Canceled, false},
		{domain.ReasonCloudRejected, errors.New("expired"), false},
		{domain.ReasonCloudRateLimited, errors.New("429"), false},
		{domain.ReasonCloudServerError, errors.New("503"), false},
		{domain.ReasonCloudModelMissing, errors.New("missing"), false},
		{domain.ReasonCloudResponseInvalid, errors.New("invalid"), false},
		{"", nil, false},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			var remoteErr error
			if tc.cause != nil {
				remoteErr = domain.WithDiagnostic(domain.CodeRewriteRejected, domain.PhaseFormatting, tc.reason, tc.cause)
			}
			cloud := func(c context.Context, r ports.RewriteRequest) (ports.RewriteResult, error) {
				end, _ := c.Deadline()
				if time.Until(end) > cloudAttemptTimeout {
					t.Fatal("no time reserved")
				}
				return ports.RewriteResult{Text: "cloud"}, remoteErr
			}
			calls, reports := 0, 0
			local := func(c context.Context, r ports.RewriteRequest) (ports.RewriteResult, error) {
				calls++
				if c != ctx || !reflect.DeepEqual(r, req) {
					t.Fatal("lost context or original request")
				}
				return ports.RewriteResult{Text: "local"}, nil
			}
			out, err := rewriteWithFallback(ctx, req, cloud, local, func(reason string) {
				reports++
				if reason != tc.reason {
					t.Fatal("wrong diagnostic")
				}
			})
			if tc.fallback {
				if err != nil || out.Text != "local" || calls != 1 || reports != 1 {
					t.Fatalf("fallback %q %v calls %d reports %d", out.Text, err, calls, reports)
				}
			} else if err != remoteErr || out.Text != "cloud" || calls != 0 || reports != 0 {
				t.Fatalf("unexpected fallback %q %v", out.Text, err)
			}
		})
	}
}

func TestNetworkFallbackRequiresInstalledModelAndLiveSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	offline := domain.WithDiagnostic(domain.CodeRewriteRejected, domain.PhaseFormatting, domain.ReasonCloudConnection, errors.New("offline"))
	cloud := func(c context.Context, _ ports.RewriteRequest) (ports.RewriteResult, error) {
		if c == ctx {
			return ports.RewriteResult{}, offline
		}
		cancel()
		return ports.RewriteResult{}, offline
	}
	local := func(context.Context, ports.RewriteRequest) (ports.RewriteResult, error) {
		t.Fatal("unexpected local inference")
		return ports.RewriteResult{}, nil
	}
	report := func(string) { t.Fatal("unexpected fallback") }
	for _, tc := range []struct {
		prefill bool
		worker  rewriteAttempt
	}{{false, nil}, {true, local}, {false, local}} {
		if _, err := rewriteWithFallback(ctx, ports.RewriteRequest{Prefill: tc.prefill}, cloud, tc.worker, report); err != offline {
			t.Fatal(err)
		}
	}
}

// Exercise the actual provider error wrapping and shared rewrite stages
// against a closed loopback listener. Session delivery stays outside both.
func TestNetworkFallbackAfterProviderConnectionFailure(t *testing.T) {
	server := httptest.NewServer(nil)
	server.Close()
	s, err := cloudpolish.NewAPICompletion(cloudpolish.OpenAICompatible, "synthetic", "model", server.URL, "chat")
	if err != nil {
		t.Fatal(err)
	}
	defer s.CloseCompletion()
	req := ports.RewriteRequest{Text: "今天天气很好。", Scene: "chat"}
	localCalls := 0
	local := func(_ context.Context, r ports.RewriteRequest) (ports.RewriteResult, error) {
		localCalls++
		return ports.RewriteResult{Text: r.Text}, nil
	}
	var reason string
	result, err := rewriteWithFallback(context.Background(), req, s.Rewrite, local, func(r string) { reason = r })
	if err != nil || result.Text != req.Text || localCalls != 1 || reason != domain.ReasonCloudConnection {
		t.Fatalf("local %d reason %q error %v", localCalls, reason, err)
	}
}
