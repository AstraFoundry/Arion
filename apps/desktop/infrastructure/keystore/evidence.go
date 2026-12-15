package keystore

import (
	"context"

	"arion.local/desktop/infrastructure/secrets"
)

const (
	EvidenceKeyAccount = "memory-evidence-key"
	// EndpointKeyAccount is the loopback model endpoint's bearer key.
	EndpointKeyAccount = "memory-endpoint-key"
)

// EvidenceKey uses the same create/existing lifecycle as other protected
// profile keys. The profile service separates development and release data.
func EvidenceKey(ctx context.Context, service string, existing bool) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if existing {
		return secrets.ExistingKey(service, EvidenceKeyAccount)
	}
	return secrets.Key(service, EvidenceKeyAccount)
}
