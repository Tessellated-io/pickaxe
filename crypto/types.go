package crypto

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
)

// Signer is a signer that can sign bytes
type Signer interface {
	// PublicKey returns the compressed public key.
	PublicKey(ctx context.Context, traceId traceid.TraceId) ([]byte, error)

	// Sign the given digest and return a signature
	Sign(ctx context.Context, digest []byte, traceId traceid.TraceId) ([]byte, error)
}
