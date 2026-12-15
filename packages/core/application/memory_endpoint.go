package application

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"arion.local/core/domain/ports"
)

const (
	endpointMaxMessages = 32
	endpointMaxBytes    = 256 * 1024
	endpointMaxTokens   = 2048
)

var (
	errEndpointRequest     = errors.New("BAD_REQUEST")
	errEndpointUnavailable = errors.New("IO_FAILED")
)

// CompleteEndpoint runs one loopback chat completion on the local worker.
// Dictation cancels it and holds later calls, the same way portal tasks wait.
// The completion has no cloud route.
func (r *PortalInferenceRouter) CompleteEndpoint(ctx context.Context, req ports.EndpointCompletion) (string, error) {
	if err := validateEndpoint(req); err != nil {
		return "", err
	}
	r.mu.Lock()
	completer := r.endpoint
	r.mu.Unlock()
	if completer == nil {
		return "", errEndpointUnavailable
	}
	taskCtx, release, err := r.reserve(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	if err := taskCtx.Err(); err != nil {
		return "", err
	}
	select {
	case r.slot <- struct{}{}:
	case <-taskCtx.Done():
		return "", taskCtx.Err()
	}
	defer func() { <-r.slot }()
	text, err := completer.Complete(taskCtx, req)
	if cancelErr := taskCtx.Err(); cancelErr != nil {
		return "", cancelErr
	}
	return text, err
}

func validateEndpoint(req ports.EndpointCompletion) error {
	if len(req.Messages) == 0 || len(req.Messages) > endpointMaxMessages || req.MaxTokens < 0 || req.MaxTokens > endpointMaxTokens {
		return errEndpointRequest
	}
	total := 0
	for _, message := range req.Messages {
		switch message.Role {
		case "system", "user", "assistant", "tool":
		default:
			return errEndpointRequest
		}
		if message.Content == "" || !utf8.ValidString(message.Content) || strings.ContainsRune(message.Content, 0) {
			return errEndpointRequest
		}
		total += len(message.Content)
		if total > endpointMaxBytes {
			return errEndpointRequest
		}
	}
	return nil
}
