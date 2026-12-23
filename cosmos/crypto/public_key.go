package crypto

import (
	"context"
	"fmt"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	dcrsecp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"

	"github.com/tessellated-io/pickaxe/crypto"
	"github.com/tessellated-io/pickaxe/errorsx"
)

func PublicKeyFromPublicKeyBytes(
	ctx context.Context,
	publicKeyBytes []byte,
	keyAlgorithm crypto.KeyAlgorithm,
) (cryptotypes.PubKey, error) {
	// TODO: support additional key algorithms as they are added
	switch keyAlgorithm {
	case crypto.KeyAlgorithmSecp256k1:
		return publicKeyFromSecp256k1Bytes(ctx, publicKeyBytes)
	default:
		return nil, fmt.Errorf("%w: public keys for key algorithm %s", errorsx.ErrUnimplemented, keyAlgorithm)
	}
}

func publicKeyFromSecp256k1Bytes(ctx context.Context, publicKeyBytes []byte) (cryptotypes.PubKey, error) {
	if len(publicKeyBytes) != secp256k1.PubKeySize {
		return nil, fmt.Errorf("unexpected public key length: %d", len(publicKeyBytes))
	}

	// Validate that the public key is on the curve. cosmos-sdk provides no such utility and uses the decred library internally.
	publicKey, err := dcrsecp256k1.ParsePubKey(publicKeyBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid secp256k1 public key: %w", err)
	}

	cosmosPublicKey := &secp256k1.PubKey{
		Key: publicKey.SerializeCompressed(),
	}

	return cosmosPublicKey, nil
}
