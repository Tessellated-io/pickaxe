package crypto

import (
	"context"
	"fmt"

	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/types"

	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type softSigner struct {
	privateKey types.PrivKey
	logger     *log.Logger
}

var _ Signer = (*softSigner)(nil)

// Softsigner creates a softsigner capable of signing with the secp256k1 curve.
// TODO: Support additional algorithms here.
func NewSoftSigner(
	mnemonic string,
	coinType uint32,
	logger *log.Logger,
) (Signer, error) {
	path := hd.CreateHDPath(coinType, 0, 0).String()

	algo := hd.Secp256k1
	derived, err := algo.Derive()(mnemonic, "", path)
	if err != nil {
		return nil, fmt.Errorf("unable to derive private key: %w", err)
	}

	privateKey := algo.Generate()(derived)

	s := &softSigner{
		privateKey: privateKey,

		logger: logger.With("module", "soft_signer"),
	}

	return s, nil
}

// Signer

func (s *softSigner) PublicKey(ctx context.Context, traceId traceid.TraceId) ([]byte, error) {
	return s.privateKey.PubKey().Bytes(), nil
}

func (s *softSigner) Sign(ctx context.Context, digest []byte, traceId traceid.TraceId) ([]byte, error) {
	logger := s.logger.With("trace_id", traceId)
	logger.Debug("signing digest")

	return s.privateKey.Sign(digest)
}
