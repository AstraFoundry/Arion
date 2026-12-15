package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/internal/contracttest"
)

func TestRequestFailureCodes(t *testing.T) {
	conn := Connection{Endpoint: contracttest.Endpoint, Token: "placeholder-key"}
	tests := []struct {
		status int
		health bool
		want   ports.MemoryFailureCode
	}{
		{http.StatusUnauthorized, true, ports.MemoryCodeRejected},
		{http.StatusForbidden, false, ports.MemoryCodeRejected},
		{http.StatusUnprocessableEntity, false, ports.MemoryCodePayloadRejected},
		{http.StatusServiceUnavailable, true, ports.MemoryCodeHealth},
		{http.StatusServiceUnavailable, false, ports.MemoryCodeUnreachable},
		{http.StatusOK, true, ports.MemoryCodeHealth},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d/health=%t", tt.status, tt.health), func(t *testing.T) {
			client := contracttest.Client(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				fmt.Fprint(w, "Placeholder response body")
			}))
			var response struct{ Status string }
			err := Request(t.Context(), client, conn, http.MethodGet, "/fixture", nil, &response, http.StatusOK, tt.health)
			if !errors.Is(err, tt.want) || err.Error() != string(tt.want) {
				t.Fatalf("failure code: %v", err)
			}
		})
	}
	client := &http.Client{Transport: failedTransport{}}
	err := Request(t.Context(), client, conn, http.MethodGet, "/fixture", nil, nil, http.StatusOK, true)
	if err != ports.MemoryCodeUnreachable {
		t.Fatalf("connection failure: %v", err)
	}
}

type failedTransport struct{}

func (failedTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("placeholder transport detail")
}
