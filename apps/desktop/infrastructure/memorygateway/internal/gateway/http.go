package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

// Connection is resolved by the exact target ID on each operation.
type Connection struct {
	Endpoint        string
	Token           string
	RemoteConfirmed bool
}

type Resolve func(context.Context, ports.MemoryTarget) (Connection, error)

// Status preserves a response code for adapters that recognize a specific
// protocol outcome. The error text always contains only the mapped code.
type Status struct {
	HTTP int
	Code ports.MemoryFailureCode
}

func (s Status) Error() string { return s.Code.Error() }
func (s Status) Unwrap() error { return s.Code }

// ScopedQuery supplies scene context to APIs that accept one query string
// and have no app, host or repository filter.
func ScopedQuery(r ports.MemoryRecallRequest) string {
	parts := []string{r.Query}
	for _, value := range []string{r.Scope.AppID, r.Scope.Host, r.Scope.Repository} {
		if value != "" {
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, "\n")
}

func Open(ctx context.Context, target ports.MemoryTarget, kind domain.MemoryOutboundTarget, resolve Resolve) (Connection, error) {
	if err := ctx.Err(); err != nil {
		return Connection{}, err
	}
	if resolve == nil || target.ID == "" || target.Kind != kind {
		return Connection{}, ports.MemoryCodeAddress
	}
	conn, err := resolve(ctx, target)
	if err != nil {
		if ctx.Err() != nil {
			return Connection{}, ctx.Err()
		}
		return Connection{}, ports.MemoryCodeRejected
	}
	loopback, err := domain.MemoryEndpointIsLoopback(conn.Endpoint)
	if err != nil {
		return Connection{}, ports.MemoryCodeAddress
	}
	endpoint, err := url.Parse(conn.Endpoint)
	if err != nil || endpoint.ForceQuery || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return Connection{}, ports.MemoryCodeAddress
	}
	if !loopback && !conn.RemoteConfirmed {
		return Connection{}, ports.MemoryCodeRemote
	}
	return conn, nil
}

func Request(ctx context.Context, client *http.Client, conn Connection, method, path string, input, output any, expected int, health bool) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return ports.MemoryCodePayloadRejected
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(conn.Endpoint, "/")+path, body)
	if err != nil {
		return ports.MemoryCodeAddress
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if conn.Token != "" {
		req.Header.Set("Authorization", "Bearer "+conn.Token)
	}
	if client == nil {
		client = http.DefaultClient
	}
	// A redirect may change the target's identity or expose its content.
	httpClient := *client
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ports.MemoryCodeUnreachable
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ports.MemoryCodeRejected
	case resp.StatusCode != expected && health:
		return ports.MemoryCodeHealth
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return Status{resp.StatusCode, ports.MemoryCodePayloadRejected}
	case resp.StatusCode != expected:
		return ports.MemoryCodeUnreachable
	case output == nil:
		return ctx.Err()
	}
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || len(data) > limit || json.Unmarshal(data, output) != nil {
		return ports.MemoryCodeHealth
	}
	return nil
}
