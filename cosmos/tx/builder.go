package tx

import (
	"context"
	"fmt"
	"sync"

	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdktypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/crypto"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type builder struct {
	authClient rpc.AuthClient
	signer     crypto.Signer

	cachedAddress   string
	cachedAddressMu *sync.RWMutex

	logger *log.Logger
}

var _ Builder = (*builder)(nil)

func NewBuilder(
	authClient rpc.AuthClient,
	signer crypto.Signer,
	logger *log.Logger,
) Builder {
	b := &builder{
		authClient: authClient,
		signer:     signer,

		cachedAddress:   "",
		cachedAddressMu: &sync.RWMutex{},

		logger: logger.With("module", "cosmos_tx_builder"),
	}

	return b
}

// Builder

func (b *builder) BuildSignedTransaction(ctx context.Context, msgs []sdktypes.Msg, traceId traceid.TraceId) error {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)
	logger.Debug("building transactions from messages")

	publicKey := cryptotypes.PubKey{}

	logger = logger.With("address")

}

// Helpers

// getSignerAddress is a thread safe getter for the address from the given signer. It caches the address to prevent rederivation.
func (b *builder) getSignerAddress(ctx context.Context, traceId traceid.TraceId) (string, error) {
	// Fast read lock to get the cached value, returning if a cached version exists.
	b.cachedAddressMu.RLock()
	cachedAddress := b.cachedAddress
	b.cachedAddressMu.RUnlock()

	if cachedAddress != "" {
		return cachedAddress, nil
	}

	// Lock for setting the address, checking if someone else beat us to caching it.
	b.cachedAddressMu.Lock()
	defer b.cachedAddressMu.Unlock()

	if b.cachedAddress != "" {
		return b.cachedAddress, nil
	}

	// Get signer pubkey and derive address
	publicKeyBytes, err := b.signer.PublicKey(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get public key of signer: %w", err)
	}
	
}
