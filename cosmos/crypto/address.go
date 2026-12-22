package crypto

import (
	"context"
	"errors"
	"fmt"

	"github.com/cometbft/cometbft/crypto/secp256k1"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	dcrsecp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"

	"github.com/tessellated-io/pickaxe/crypto"
	"github.com/tessellated-io/pickaxe/errorsx"
)

func AddressFromPublicKeyBytes(
	ctx context.Context,
	addressPrefix string,
	publicKeyBytes []byte,
	keyAlgorithm crypto.KeyAlgorithm,
) (string, error) {
	// Make sure address prefix is valid
	err := validateAddressPrefix(addressPrefix)
	if err != nil {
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

	// Validate that the public key is on the curve. cosmos-sdk provides no such utility and uses the decred library internally.
	if _, err := dcrsecp256k1.ParsePubKey(publicKeyBytes); err != nil {
		return "", fmt.Errorf("invalid secp256k1 public key: %w", err)
	}

	address, err := bech32.ConvertAndEncode(addressPrefix, publicKey.Address())
	if err != nil {
		return "", fmt.Errorf("unable to encode account address: %w", err)
	}
	return address, nil
}

func validateAddressPrefix(addressPrefix string) error {
	if addressPrefix == "" {
		return errors.New("address prefix cannot be empty")
	}

	if len(addressPrefix) > 83 {
		return fmt.Errorf("address prefix exceeds maximum length: %d", len(addressPrefix))
	}

	for _, c := range addressPrefix {
		if c < 33 || c > 126 {
			return fmt.Errorf("invalid character in address prefix: %q", c)
		}
	}

	return nil
}
