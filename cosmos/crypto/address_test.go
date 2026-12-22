package crypto_test

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/cosmos/cosmos-sdk/types/bech32"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cosmoscrypto "github.com/tessellated-io/pickaxe/cosmos/crypto"
	"github.com/tessellated-io/pickaxe/crypto"
	"github.com/tessellated-io/pickaxe/errorsx"
)

const (
	testPublicKey = "034FEF9CD7C4C63588D3B03FEB5281B9D232CBA34D6F3D71AEE59211FFBFE1FE87"
	testAddress   = "cosmos1w34k53py5v5xyluazqpq65agyajavep2rflq6h"
)

func TestAddressFromPublicKeyBytes(t *testing.T) {
	publicKey, err := hex.DecodeString(testPublicKey)
	require.NoError(t, err)

	address, err := cosmoscrypto.AddressFromPublicKeyBytes(
		t.Context(),
		"cosmos",
		publicKey,
		crypto.KeyAlgorithmSecp256k1,
	)

	require.NoError(t, err)
	assert.Equal(t, testAddress, address)
}

func TestAddressFromPublicKeyBytes_DifferentPrefixes(t *testing.T) {
	publicKey, err := hex.DecodeString(testPublicKey)
	require.NoError(t, err)

	_, expectedBytes, err := bech32.DecodeAndConvert(testAddress)
	require.NoError(t, err)

	prefixes := []string{
		"cosmos",
		"osmo",
		"agoric",
		"juno",
	}

	for _, prefix := range prefixes {
		t.Run(prefix, func(t *testing.T) {
			address, err := cosmoscrypto.AddressFromPublicKeyBytes(
				t.Context(),
				prefix,
				publicKey,
				crypto.KeyAlgorithmSecp256k1,
			)
			require.NoError(t, err)

			actualPrefix, actualBytes, err := bech32.DecodeAndConvert(address)
			require.NoError(t, err)

			assert.Equal(t, prefix, actualPrefix)
			assert.Equal(t, expectedBytes, actualBytes)
		})
	}
}

func TestAddressFromPublicKeyBytes_InvalidPublicKey(t *testing.T) {
	testCases := []struct {
		name      string
		publicKey []byte
	}{
		{
			name:      "nil",
			publicKey: nil,
		},
		{
			name:      "empty",
			publicKey: []byte{},
		},
		{
			name:      "too short",
			publicKey: make([]byte, 32),
		},
		{
			name:      "too long",
			publicKey: make([]byte, 34),
		},
		{
			name:      "invalid compressed key prefix",
			publicKey: make([]byte, 33),
		},
		{
			name:      "uncompressed public key",
			publicKey: make([]byte, 65),
		},
		{
			name:      "invalid curve point",
			publicKey: append([]byte{0x02}, make([]byte, 32)...),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			address, err := cosmoscrypto.AddressFromPublicKeyBytes(
				t.Context(),
				"cosmos",
				testCase.publicKey,
				crypto.KeyAlgorithmSecp256k1,
			)

			assert.Error(t, err)
			assert.Empty(t, address)
		})
	}
}

func TestAddressFromPublicKeyBytes_UnsupportedAlgorithm(t *testing.T) {
	publicKey, err := hex.DecodeString(testPublicKey)
	require.NoError(t, err)

	algorithms := []crypto.KeyAlgorithm{
		crypto.KeyAlgorithmUnknown,
		crypto.KeyAlgorithm(255),
	}

	for _, algorithm := range algorithms {
		address, err := cosmoscrypto.AddressFromPublicKeyBytes(
			t.Context(),
			"cosmos",
			publicKey,
			algorithm,
		)

		assert.ErrorIs(t, err, errorsx.ErrUnimplemented)
		assert.Empty(t, address)
	}
}

func TestValidateAddressPrefix(t *testing.T) {
	prefixes := []string{
		"cosmos",
		"osmo",
		"agoric",
		"a",
		"!",
		"~",
		strings.Repeat("a", 83),
	}

	for _, prefix := range prefixes {
		assert.NoError(t, cosmoscrypto.ValidateAddressPrefix(prefix))
	}
}

func TestValidateAddressPrefix_Invalid(t *testing.T) {
	testCases := []struct {
		name   string
		prefix string
	}{
		{
			name:   "empty",
			prefix: "",
		},
		{
			name:   "whitespace",
			prefix: " ",
		},
		{
			name:   "leading whitespace",
			prefix: " cosmos",
		},
		{
			name:   "trailing whitespace",
			prefix: "cosmos ",
		},
		{
			name:   "embedded whitespace",
			prefix: "cos mos",
		},
		{
			name:   "newline",
			prefix: "cosmos\n",
		},
		{
			name:   "tab",
			prefix: "cosmos\t",
		},
		{
			name:   "null byte",
			prefix: "cosmos\x00",
		},
		{
			name:   "delete character",
			prefix: "cosmos\x7f",
		},
		{
			name:   "non ascii",
			prefix: "cösmos",
		},
		{
			name:   "too long",
			prefix: strings.Repeat("a", 84),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
<<<<<<< HEAD
			assert.Error(t, cosmoscrypto.ValidateAddressPrefix(testCase.prefix))
=======
			assert.Error(t, validateAddressPrefix(testCase.prefix))
>>>>>>> origin/main
		})
	}
}
