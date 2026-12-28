package cloudpolish

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arion.local/core/domain/ports"
)

// TrustedRouter lists its models to anyone. The key is checked on its own,
// stays off the model list, and signs only TrustedRouter's completions.
func TestTrustedRouterChecksKeyApartFromPublicModels(t *testing.T) {
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, strings.Join([]string{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), r.Header.Get("X-Title")}, "|"))
		switch r.URL.Path {
		case "/key":
			if r.Header.Get("Authorization") != "Bearer sk-tr-good" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"error":{"code":401,"message":"Invalid API key"}}`)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"label":"key"}}`)
		case "/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"openai/gpt-6-luna"},{"id":"anthropic/claude-sonnet-5.5"}]}`)
		case "/chat/completions":
			_ = json.NewEncoder(w).Encode(gatewayResponse("chat", "今天天气很好。", ""))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	secrets := &memorySecrets{}
	s := newTestService(secrets, srv.URL)
	expect := func(step string, want ...string) {
		t.Helper()
		if got := strings.Join(requests, "\n"); got != strings.Join(want, "\n") {
			t.Fatalf("%s sent:\n%s", step, got)
		}
		requests = nil
	}

	if err := s.ConnectKey(TrustedRouter, "sk-tr-bad", ""); CodeOf(err) != CodeRejected {
		t.Fatalf("bad key: %v", err)
	}
	if st := s.Status(); st.Phase != Disconnected || st.FailureProvider != TrustedRouter || secrets.puts != 0 {
		t.Fatalf("bad key status %+v, writes %d", st, secrets.puts)
	}
	expect("bad key", "GET|/key|Bearer sk-tr-bad|Arion")

	if err := s.ConnectKey(TrustedRouter, "sk-tr-good", ""); err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if st.Phase != Connected || st.Model != "openai/gpt-6-luna" || strings.Join(st.Models, ",") != "anthropic/claude-sonnet-5.5,openai/gpt-6-luna" {
		t.Fatalf("connected %+v", st)
	}
	const list = "GET|/models?output_modalities=text||Arion"
	expect("connect", "GET|/key|Bearer sk-tr-good|Arion", list)

	s.ListModels()
	expect("refresh", list)

	if _, err := s.Rewrite(context.Background(), ports.RewriteRequest{Text: "今天天气很好。", Scene: "chat", Punctuation: "omit"}); err != nil {
		t.Fatal(err)
	}
	expect("rewrite", "POST|/chat/completions|Bearer sk-tr-good|Arion")
}
