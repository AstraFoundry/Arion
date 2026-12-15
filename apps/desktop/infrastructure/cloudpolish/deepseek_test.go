package cloudpolish

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"arion.local/desktop/infrastructure/llm/prompt"
	"arion.local/desktop/internal/account"
)

type platformTransport func(*http.Request) *http.Response

func (f platformTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	resp := f(r)
	resp.Request = r
	return resp, nil
}

func reply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

const initReply = `{"code":0,"data":{"biz_code":0,"biz_data":{"authorize_url":"https://platform.deepseek.com/dsh/authorize?id=opaque","authorize_id":"opaque","expires_in":60}}}`

// CLD-A08: real loopback, simulated Platform, catalog and Messages responses.
func TestDeepSeekAccount(t *testing.T) {
	t.Setenv("REPUBLIC_DEEPSEEK_API_BASE", "https://other.invalid")
	t.Setenv("REPUBLIC_DEEPSEEK_API_KEY", "unrelated")
	store := &memorySecrets{}
	s := newTestService(store, "https://override.invalid")
	key := Credential{Provider: DeepSeek, APIKey: "saved-key", Model: "deepseek-chat"}
	keyJSON, _ := json.Marshal(key)
	store.Put(credentialAccountFor(DeepSeek), string(keyJSON))
	s.Load()
	var init map[string]string
	listed, completed, revoked := 0, 0, 0
	s.client.Transport = platformTransport(func(r *http.Request) *http.Response {
		if r.URL.Scheme != "https" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Client-Version") != "1.2.3" || r.Header.Get("X-Client-Platform") == "" {
			t.Fatal("unexpected transport or client identity")
		}
		token := r.Header.Get(deepSeekHeader)
		if r.URL.Host == "api.deepseek.com" && token != "account-grant" {
			t.Fatal("missing dedicated grant")
		}
		switch r.Method + " " + r.URL.String() {
		case "POST https://platform.deepseek.com/auth-api/v0/dsh/auth_init":
			if json.NewDecoder(r.Body).Decode(&init) != nil || init["code_challenge_method"] != "S256" || init["login_source"] != "desktop" ||
				init["state"] == "" || init["locale"] != "zh_CN" || r.Header.Get("X-Client-Locale") != "zh_CN" || token != "" {
				t.Fatal("invalid PKCE initialization")
			}
			return reply(initReply)
		case "POST https://platform.deepseek.com/auth-api/v0/dsh/auth_exchange":
			var exchange map[string]string
			if err := json.NewDecoder(r.Body).Decode(&exchange); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte(exchange["code_verifier"]))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != init["code_challenge"] || exchange["code"] != "valid" ||
				exchange["redirect_uri"] != init["redirect_uri"] || len(exchange["device_id"]) != 36 || exchange["os_version"] == "" || token != "" {
				t.Fatal("invalid authorization exchange")
			}
			return reply(`{"code":0,"data":{"biz_code":0,"biz_data":{"token":"account-grant","authorized_url":"https://platform.deepseek.com/dsh/authorized"}}}`)
		case "GET https://api.deepseek.com/models":
			listed++
			return reply(`{"data":[{"id":"deepseek-flash"},{"id":"deepseek-v4-pro"}]}`)
		case "POST https://api.deepseek.com/anthropic/v1/messages":
			completed++
			var body struct {
				Model    string
				Thinking struct{ Type string }
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "deepseek-flash" || body.Thinking.Type != "disabled" {
				t.Errorf("messages request %+v", body)
			}
			return reply(`{"type":"message","role":"assistant","content":[{"type":"text","text":"Done."}],"stop_reason":"end_turn"}`)
		case "POST https://platform.deepseek.com/auth-api/v0/users/logout":
			if token != "account-grant" {
				t.Fatal("wrong grant revoked")
			}
			revoked++
			return reply(`{"code":0,"data":{"biz_code":0,"biz_data":{}}}`)
		default:
			t.Fatalf("unexpected destination %s", r.URL.Path)
			return nil
		}
	})
	s.browser = func(raw string) error {
		if raw != "https://platform.deepseek.com/dsh/authorize?id=opaque" {
			t.Fatal("browser destination")
		}
		u, err := url.Parse(init["redirect_uri"])
		if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/oauth/callback" {
			t.Fatal("redirect must be loopback")
		}
		for _, query := range []string{"state=wrong&code=bad", "state=" + init["state"] + "&code=bad&code=duplicate", "state=" + init["state"] + "&state=other&code=bad", "state=" + init["state"] + "&code=valid"} {
			res, err := http.Get(u.String() + "?" + query)
			if err != nil {
				return err
			}
			res.Body.Close()
		}
		return nil
	}
	if err := s.SignInDeepSeek("zh-CN"); err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if st.Provider != DeepSeekAccount || st.Phase != Connected || st.Model != "deepseek-flash" || listed != 1 || len(st.Saved) != 2 {
		t.Fatalf("connection %+v", st)
	}
	safe, _ := json.Marshal(st)
	if strings.Contains(string(safe), "account-grant") || store.credential(t).AccountToken != "account-grant" {
		t.Fatal("incorrect grant storage")
	}
	reloaded := newTestService(store, "")
	reloaded.client.Transport = s.client.Transport
	reloaded.Load()
	if !reloaded.Ready() || listed != 1 {
		t.Fatal("startup must restore without requests")
	}
	result, err := reloaded.Complete(context.Background(), prompt.ChatRequest{Messages: []prompt.Message{{Role: "user", Content: "Done"}}, MaxTokens: 128})
	if err != nil || result.Text != "Done." || completed != 1 {
		t.Fatalf("completion %q %v", result.Text, err)
	}
	if err := reloaded.Disconnect(); err != nil || revoked != 1 {
		t.Fatalf("disconnect: %v", err)
	}
	if _, err := store.Get(credentialAccountFor(DeepSeekAccount)); !errors.Is(err, account.ErrNotFound) {
		t.Fatal("grant retained")
	}
	if raw, _ := store.Get(credentialAccountFor(DeepSeek)); raw != string(keyJSON) {
		t.Fatal("API key changed")
	}
}

func TestDeepSeekGrantBoundaries(t *testing.T) {
	for _, raw := range []string{"https://attacker.invalid/dsh/authorize", "https://user@platform.deepseek.com/dsh/authorize", "https://platform.deepseek.com/dsh/authorize#data", "http://platform.deepseek.com/dsh/authorize", "https://platform.deepseek.com/other"} {
		if deepSeekPage(raw, "/dsh/authorize") {
			t.Fatal("accepted unsafe URL")
		}
	}
	s := newTestService(&memorySecrets{}, "")
	if err := s.ConnectKey(DeepSeekAccount, "key", ""); CodeOf(err) != CodeRejected {
		t.Fatal("API key accepted for account")
	}
	if _, err := NewAPICompletion(DeepSeekAccount, "key", "model", "", ""); err == nil {
		t.Fatal("evaluation accepted account")
	}
	for _, token := range []string{"", "a b", "a\r\nInjected: secret"} {
		if (Credential{Provider: DeepSeekAccount, AccountToken: token}).valid() {
			t.Fatal("invalid grant")
		}
	}
	s.client.Transport = platformTransport(func(r *http.Request) *http.Response {
		if r.URL.Host != "api.deepseek.com" {
			t.Fatal("grant left fixed API")
		}
		res := reply("")
		res.StatusCode = 307
		res.Header.Set("Location", "https://attacker.invalid/models")
		return res
	})
	p, err := s.open(Credential{Provider: DeepSeekAccount, AccountToken: "grant"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := s.listModels(context.Background(), p); err == nil {
		t.Fatal("redirect accepted")
	}
}

func TestDeepSeekCancelKeepsConnection(t *testing.T) {
	store := &memorySecrets{}
	s := newTestService(store, "")
	s.credential = Credential{Provider: DeepSeek, APIKey: "key"}
	s.model = "deepseek-chat"
	cancelled := false
	s.client.Transport = platformTransport(func(r *http.Request) *http.Response {
		switch r.URL.Path {
		case "/auth-api/v0/dsh/auth_init":
			return reply(initReply)
		case "/auth-api/v0/dsh/auth_cancel":
			cancelled = true
			return reply(`{"code":0,"data":{"biz_code":0}}`)
		default:
			t.Fatal("unexpected exchange")
			return nil
		}
	})
	s.browser = func(string) error { s.Cancel(); return nil }
	if err := s.SignInDeepSeek("en"); CodeOf(err) != CodeCancelled || !cancelled || !s.Ready() || s.Status().Model != "deepseek-chat" || s.Status().Provider != DeepSeek || s.Status().Failure != "" || store.puts != 0 {
		t.Fatalf("cancel %v %+v", err, s.Status())
	}
}
