package tx

import (
	"context"
	"fmt"
	"sync"

	sdktypes "github.com/cosmos/cosmos-sdk/types"
	cosmoscrypto "github.com/tessellated-io/pickaxe/cosmos/crypto"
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

	signerAddress, err := b.getSignerAddress(ctx, traceId)
	if err != nil {
		return fmt.Errorf("unable to get signer address when building tx: %w", err)
	}
	logger = logger.With("address")
	logger.Debug("determined signer address")

	signerAccount, err := b.authClient.Account(ctx, signerAddress, traceId)
	if err != nil {
		return fmt.Errorf("unable to get signer account for %s when building tx: %w", signerAddress, err)
	}
	accountNumber := signerAccount.AccountNumber()
	sequence := signerAccount.Sequence()
	logger = logger.With("account", accountNumber, "sequence", sequence)
	logger.Debug("retrieved signing info for account")

	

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

	// Get signer pubkey bytes and key algorithm
	publicKeyBytes, err := b.signer.PublicKey(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get public key of signer: %w", err)
	}
	keyAlgorithm, err := b.signer.KeyAlgorithm(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get key algorithm of signer: %w", err)
	}

	// Get the address prefix for the signer
	addressPrefix, err := b.authClient.Bech32Prefix(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get address prefix for signer: %w")
	}

	// Derive an address
	address, err := cosmoscrypto.AddressFromPublicKeyBytes(ctx, addressPrefix, publicKeyBytes, keyAlgorithm)
	if err != nil {
		return "", fmt.Errorf("unable to derive address for signer: %w", err)
	}

	// Cache and return
	b.cachedAddress = address

	return address, nil
}
