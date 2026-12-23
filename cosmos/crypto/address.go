package crypto

import (
	"context"
	"errors"
	"fmt"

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
	// Make sure address prefix is valid
	err := ValidateAddressPrefix(addressPrefix)
	if err != nil {
		return "", err
	}

	// TODO: support additional key algorithms as they are added
	switch keyAlgorithm {
	case crypto.KeyAlgorithmSecp256k1:
		return addressFromSecp256k1Bytes(ctx, addressPrefix, publicKeyBytes)
	default:
		return "", fmt.Errorf("%w: cosmos address derivation for key algorithm %s", errorsx.ErrUnimplemented, keyAlgorithm)
	}
}

func ValidateAddressPrefix(addressPrefix string) error {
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

func addressFromSecp256k1Bytes(ctx context.Context, addressPrefix string, publicKeyBytes []byte) (string, error) {
	// Get the public key
	publicKey, err := publicKeyFromSecp256k1Bytes(ctx, publicKeyBytes)
	if err != nil {
		return "", err
	}

	address, err := bech32.ConvertAndEncode(addressPrefix, publicKey.Address())
	if err != nil {
		return "", fmt.Errorf("unable to encode account address: %w", err)
	}
	return address, nil
}
