package modelendpoint

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"arion.local/core/domain/ports"
)

const (
	maxBody        = 1 << 20
	requestTimeout = 15 * time.Second
)

// Handler serves the OpenAI-compatible loopback routes. Complete is the
// local worker path; the requested model name is not a route.
type Handler struct {
	Key      func() string
	Complete func(context.Context, ports.EndpointCompletion) (string, error)
	ModelID  string
	Observe  func(code string, elapsed time.Duration)
	Now      func() time.Time
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	if !fromLoopback(r.RemoteAddr) {
		h.finish(w, http.StatusForbidden, "FORBIDDEN", started)
		return
	}
	key := ""
	if h.Key != nil {
		key = h.Key()
	}
	if !authorized(r.Header.Get("Authorization"), key) {
		h.finish(w, http.StatusUnauthorized, "UNAUTHORIZED", started)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
		h.models(w, started)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/embeddings":
		h.finish(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", started)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
		h.chat(w, r, started)
	default:
		h.finish(w, http.StatusNotFound, "NOT_FOUND", started)
	}
}

func (h Handler) models(w http.ResponseWriter, started time.Time) {
	if h.ModelID == "" {
		h.finish(w, http.StatusInternalServerError, "IO_FAILED", started)
		return
	}
	h.finish(w, http.StatusOK, "", started, modelList{Object: "list", Data: []modelCard{{
		ID: h.ModelID, Object: "model", OwnedBy: "local",
	}}})
}

func (h Handler) chat(w http.ResponseWriter, r *http.Request, started time.Time) {
	if h.Complete == nil || h.ModelID == "" {
		h.finish(w, http.StatusInternalServerError, "IO_FAILED", started)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	var body chatRequest
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.Stream {
		h.finish(w, http.StatusBadRequest, "BAD_REQUEST", started)
		return
	}
	messages := make([]ports.EndpointMessage, len(body.Messages))
	for i, message := range body.Messages {
		messages[i] = ports.EndpointMessage{Role: message.Role, Content: message.Content}
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	text, err := h.Complete(ctx, ports.EndpointCompletion{Messages: messages, MaxTokens: body.MaxTokens})
	if err != nil {
		status, code := completionStatus(err)
		h.finish(w, status, code, started)
		return
	}
	now := time.Now()
	if h.Now != nil {
		now = h.Now()
	}
	h.finish(w, http.StatusOK, "", started, chatResponse{
		ID: completionID(), Object: "chat.completion", Created: now.Unix(), Model: h.ModelID,
		Choices: []chatChoice{{Message: chatMessage{Role: "assistant", Content: text}, FinishReason: "stop"}},
	})
}

func (h Handler) finish(w http.ResponseWriter, status int, code string, started time.Time, body ...any) {
	if h.Observe != nil {
		h.Observe(code, time.Since(started))
	}
	payload := any(errorBody{Error: errorCode{Code: code}})
	if status < 400 && len(body) == 1 {
		payload = body[0]
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(payload); err != nil {
		status = http.StatusInternalServerError
		buf.Reset()
		buf.WriteString("{\"error\":{\"code\":\"IO_FAILED\"}}\n")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err := w.Write(buf.Bytes())
	if err != nil && h.Observe != nil {
		h.Observe("IO_FAILED", time.Since(started))
	}
}

func completionStatus(err error) (int, string) {
	switch {
	case errors.Is(err, context.Canceled):
		return http.StatusServiceUnavailable, "CANCELLED"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "TIMEOUT"
	}
	switch err.Error() {
	case "BAD_REQUEST":
		return http.StatusBadRequest, "BAD_REQUEST"
	case "MODEL_MISSING":
		return http.StatusServiceUnavailable, "MODEL_MISSING"
	case "OFF":
		return http.StatusServiceUnavailable, "OFF"
	default:
		return http.StatusInternalServerError, "IO_FAILED"
	}
}

func fromLoopback(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func completionID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "chatcmpl-local"
	}
	return "chatcmpl-" + hex.EncodeToString(raw[:])
}

type modelList struct {
	Object string      `json:"object"`
	Data   []modelCard `json:"data"`
}

type modelCard struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	OwnedBy string `json:"owned_by"`
}

type chatRequest struct {
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens"`
	Stream    bool          `json:"stream"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	ID      string       `json:"id"`
	Object  string       `json:"object"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Choices []chatChoice `json:"choices"`
}

type chatChoice struct {
	Index        int         `json:"index"`
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type errorBody struct {
	Error errorCode `json:"error"`
}

type errorCode struct {
	Code string `json:"code"`
}
