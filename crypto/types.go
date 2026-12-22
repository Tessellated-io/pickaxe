package crypto

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
)

// Signer is a signer that can sign bytes
type Signer interface {
	// PublicKey returns the compressed public key.
	PublicKey(ctx context.Context, traceId traceid.TraceId) ([]byte, error)

	// Sign signs the given message using ECDSA with SHA-256.
	// The message must be unhashed. The signature is returned
	// as the 64-byte concatenation of R and S.
	Sign(ctx context.Context, message []byte, traceId traceid.TraceId) ([]byte, error)
}
