package crypto

import (
	"context"
	"errors"
	"fmt"

	"github.com/cometbft/cometbft/crypto/secp256k1"
	"github.com/cosmos/cosmos-sdk/types/bech32"

	"github.com/tessellated-io/pickaxe/crypto"
	"github.com/tessellated-io/pickaxe/errorsx"
)

func AddressFromPublicKeyBytes(
	ctx context.Context,
	addressPrefix string,
	publicKeyBytes []byte,
	keyAlgorithm crypto.KeyAlgorithm,
) (string, error) {
	if addressPrefix == "" {
		return "", errors.New("address prefix cannot be empty")
	}

	// TODO: support additional key algorithms as they are added
	switch keyAlgorithm {
	case crypto.KeyAlgorithmSecp256k1:
		return addressFromSecp256k1Bytes(ctx, addressPrefix, publicKeyBytes)
	default:
		return "", fmt.Errorf("%w: cosmos address derivation for key algorithm %s", errorsx.ErrUnimplemented, keyAlgorithm)
	}
}

func addressFromSecp256k1Bytes(ctx context.Context, addressPrefix string, publicKeyBytes []byte) (string, error) {
	if len(publicKeyBytes) != secp256k1.PubKeySize {
		return "", fmt.Errorf("unexpected public key length: %d", len(publicKeyBytes))
	}

	publicKey := secp256k1.PubKey(publicKeyBytes)

	address, err := bech32.ConvertAndEncode(addressPrefix, publicKey.Address())
	if err != nil {
		return "", fmt.Errorf("unable to encode account address: %w", err)
	}
	return address, nil
}
