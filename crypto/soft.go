package crypto

import (
	"context"
	"errors"

	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/types"

	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type softSigner struct {
	keyAlgorithm KeyAlgorithm
	privateKey   types.PrivKey

	logger *log.Logger
}

var _ Signer = (*softSigner)(nil)

// NewSecp256k1SoftSigner creates a software-backed secp256k1 signer from a BIP39 mnemonic using the BIP44 derivation path
// m/44'/<coinType>'/0'/0/0.
func NewSecp256k1SoftSigner(
	mnemonic string,
	coinType uint32,
	logger *log.Logger,
) (Signer, error) {
	path := hd.CreateHDPath(coinType, 0, 0).String()

	algo := hd.Secp256k1
	derived, err := algo.Derive()(mnemonic, "", path)
	if err != nil {
		// Purposefully do not propagate errors, they could contain key material that clients may inadvertently log.
		return nil, errors.New("unable to derive private key")
	}

	privateKey := algo.Generate()(derived)

	s := &softSigner{
		privateKey:   privateKey,
		keyAlgorithm: KeyAlgorithmSecp256k1,

		logger: logger.With("module", "soft_signer"),
	}

	return s, nil
}

// Signer

func (s *softSigner) KeyAlgorithm(ctx context.Context, traceId traceid.TraceId) (KeyAlgorithm, error) {
	return s.keyAlgorithm, nil
}

func (s *softSigner) PublicKey(ctx context.Context, traceId traceid.TraceId) ([]byte, error) {
	return s.privateKey.PubKey().Bytes(), nil
}

func (s *softSigner) Sign(ctx context.Context, message []byte, traceId traceid.TraceId) ([]byte, error) {
	logger := s.logger.With("trace_id", traceId)
	logger.Debug("signing message")

	return s.privateKey.Sign(message)
}
