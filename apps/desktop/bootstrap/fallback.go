package bootstrap

import (
	"context"
	"errors"
	"net"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

// Reserve time within the coordinator's deadline only when local inference
// is possible. Both attempts share cancellation and one delivery decision.
const cloudAttemptTimeout = 10 * time.Second

type rewriteAttempt func(context.Context, ports.RewriteRequest) (ports.RewriteResult, error)

func rewriteWithFallback(ctx context.Context, req ports.RewriteRequest, cloud, local rewriteAttempt, report func(string)) (ports.RewriteResult, error) {
	if local == nil || req.Prefill {
		return cloud(ctx, req)
	}
	remote, cancel := context.WithTimeout(ctx, cloudAttemptTimeout)
	defer cancel()
	result, err := cloud(remote, req)
	if err == nil || ctx.Err() != nil || errors.Is(err, context.Canceled) || domain.CodeOf(err) == domain.CodeCancelled {
		return result, err
	}
	reason := domain.ReasonOf(err)
	switch reason {
	case domain.ReasonCloudConnection, domain.ReasonCloudTimeout:
	case domain.ReasonCloudTokenNetwork:
		// The token service also uses this category for HTTP failures.
		var network net.Error
		if !errors.As(err, &network) {
			return result, err
		}
	default:
		if remote.Err() != context.DeadlineExceeded || !errors.Is(err, context.DeadlineExceeded) {
			return result, err
		}
		reason = domain.ReasonCloudTimeout
	}
	report(reason)
	if err := ctx.Err(); err != nil {
		return ports.RewriteResult{}, err
	}
	// Re-run both stages on the original snapshot. Never feed a partial
	// cloud response to the local worker.
	result, err = local(ctx, req)
	if ctx.Err() != nil {
		return ports.RewriteResult{}, ctx.Err()
	}
	return result, err
}
