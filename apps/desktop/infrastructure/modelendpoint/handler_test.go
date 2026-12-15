package modelendpoint

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arion.local/core/application"
	"arion.local/core/domain/ports"
)

type gatewayFake struct {
	calls int
	req   ports.EndpointCompletion
	text  string
}

func (f *gatewayFake) Complete(_ context.Context, req ports.EndpointCompletion) (string, error) {
	f.calls++
	f.req = req
	return f.text, nil
}

func TestEndpointMPTA11(t *testing.T) {
	key, err := NewKey()
	if err != nil || !ValidKey(key) {
		t.Fatal(err)
	}
	wrongKey, err := NewKey()
	if err != nil || wrongKey == key {
		t.Fatal(err)
	}
	fake := &gatewayFake{text: "local answer"}
	router := application.NewPortalInferenceRouter(nil)
	router.SetEndpoint(fake)
	const modelID = "qwen3.5-2b-q4-k-m-metal"
	handler := Handler{Key: func() string { return key }, Complete: router.CompleteEndpoint, ModelID: modelID}

	missing := call(handler, http.MethodPost, "/v1/chat/completions", "", `{"messages":[{"role":"user","content":"hello"}]}`, "127.0.0.1:9")
	wrong := call(handler, http.MethodPost, "/v1/chat/completions", wrongKey, `{"messages":[{"role":"user","content":"hello"}]}`, "127.0.0.1:9")
	if missing.Code != http.StatusUnauthorized || wrong.Code != http.StatusUnauthorized || missing.Body.String() != wrong.Body.String() {
		t.Fatalf("auth missing=%d %s wrong=%d %s", missing.Code, missing.Body, wrong.Code, wrong.Body)
	}
	if fake.calls != 0 || strings.Contains(missing.Body.String(), key) {
		t.Fatal("rejected request reached the worker or echoed the key")
	}

	remote := call(handler, http.MethodGet, "/v1/models", key, "", "10.1.2.3:9")
	if remote.Code != http.StatusForbidden {
		t.Fatalf("remote status %d", remote.Code)
	}

	models := call(handler, http.MethodGet, "/v1/models", key, "", "127.0.0.1:9")
	var listed modelList
	if models.Code != http.StatusOK || json.Unmarshal(models.Body.Bytes(), &listed) != nil || len(listed.Data) != 1 || listed.Data[0].ID != modelID {
		t.Fatalf("models %d %s", models.Code, models.Body)
	}

	chat := call(handler, http.MethodPost, "/v1/chat/completions", key,
		`{"model":"cloud-model","messages":[{"role":"user","content":"hello"}]}`, "127.0.0.1:9")
	var completion chatResponse
	if chat.Code != http.StatusOK || json.Unmarshal(chat.Body.Bytes(), &completion) != nil {
		t.Fatalf("chat %d %s", chat.Code, chat.Body)
	}
	if completion.Model != modelID || completion.Model == "cloud-model" || len(completion.Choices) != 1 || completion.Choices[0].Message.Content != "local answer" {
		t.Fatalf("completion routed by the requested model: %#v", completion)
	}
	if fake.calls != 1 || len(fake.req.Messages) != 1 || fake.req.Messages[0].Content != "hello" {
		t.Fatalf("gateway saw %#v calls %d", fake.req, fake.calls)
	}

	embeddings := call(handler, http.MethodPost, "/v1/embeddings", key, `{"input":"hello"}`, "127.0.0.1:9")
	if embeddings.Code != http.StatusNotImplemented || fake.calls != 1 {
		t.Fatalf("embeddings %d calls %d", embeddings.Code, fake.calls)
	}
}

func call(h http.Handler, method, path, key, body, remote string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.RemoteAddr = remote
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
