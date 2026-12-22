package crypto

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
)

// KeyAlgorithm is an algorithm used for signing
type KeyAlgorithm uint8

// Signer is a signer that can sign bytes
type Signer interface {
	// KeyAlgorithm is the key algorithm the signer is using (ex. secp256k1, ed25519, etc)
	KeyAlgorithm(ctx context.Context, traceId traceid.TraceId) (KeyAlgorithm, error)

	// PublicKey returns the compressed public key.
	PublicKey(ctx context.Context, traceId traceid.TraceId) ([]byte, error)

	// Sign signs the given message using ECDSA with SHA-256.
	// The message must be unhashed. The signature is returned
	// as the 64-byte concatenation of R and S.
	Sign(ctx context.Context, message []byte, traceId traceid.TraceId) ([]byte, error)
}
