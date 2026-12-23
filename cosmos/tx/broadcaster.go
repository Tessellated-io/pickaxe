package tx

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cosmos/cosmos-sdk/types"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type broadcaster struct {
	builder    Builder
	nodeClient rpc.NodeClient
	txClient   rpc.TxClient

	pollingDelay             time.Duration
	transactionTimeoutBlocks uint64

	logger *log.Logger
}

var _ Broadcaster = (*broadcaster)(nil)

func NewBroadcaster(
	builder Builder,
	nodeClient rpc.NodeClient,
	txClient rpc.TxClient,
	pollingDelay time.Duration,
	transactionTimeoutBlocks uint64,
	logger *log.Logger,
) (Broadcaster, error) {
	if pollingDelay <= 0 {
		return nil, errors.New("polling delay must be positive")
	}
	if transactionTimeoutBlocks == 0 {
		return nil, errors.New("transaction timeout blocks must be positive")
	}

	b := &broadcaster{
		builder:                  builder,
		nodeClient:               nodeClient,
		txClient:                 txClient,
		pollingDelay:             pollingDelay,
		transactionTimeoutBlocks: transactionTimeoutBlocks,
		logger:                   logger.With("module", "cosmos_tx_broadcaster"),
	}

	return b, nil
}

// Broadcaster

func (b *broadcaster) SignAndBroadcast(ctx context.Context, msgs []types.Msg, memo string, traceId traceid.TraceId) (string, error) {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)
	logger.Debug("signing and broadcasting transaction")

	// Get the current block height
	currentBlockHeight, err := b.nodeClient.LatestBlockHeight(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get latest block height to set transaction timeout: %w", err)
	}
	timeoutBlockHeight := currentBlockHeight + b.transactionTimeoutBlocks
	if timeoutBlockHeight < currentBlockHeight {
		return "", errors.New("transaction timeout height overflow")
	}

	// Sign the transaction
	signedTransactionBytes, err := b.builder.BuildSignedTransaction(ctx, msgs, memo, timeoutBlockHeight, traceId)
	if err != nil {
		return "", err
	}

	// Broadcast the transaction
	broadcastResult, err := b.txClient.Broadcast(ctx, signedTransactionBytes, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to broadcast transaction: %w", err)
	}
	if !broadcastResult.IsSuccessful() {
		return "", fmt.Errorf(
			"unable to broadcast transaction: tx_hash=%s code=%d, codespace=%s, raw_log=%s",
			broadcastResult.Hash(), broadcastResult.Code(), broadcastResult.Codespace(), broadcastResult.RawLog(),
		)
	}
	logger = logger.With("tx_hash", broadcastResult.Hash())
	logger.Debug("transaction broadcasted with hash")

	// Poll for inclusion of transaction
	inclusionResult, err := b.waitForTxInclusion(ctx, broadcastResult.Hash(), timeoutBlockHeight, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get transaction %s status after broadcast: %w", broadcastResult.Hash(), err)
	}
	if !inclusionResult.IsSuccessful() {
		return "", fmt.Errorf(
			"transaction failed after inclusion: tx_hash=%s, code=%d, codespace=%s, raw_log=%s",
			inclusionResult.Hash(), inclusionResult.Code(), inclusionResult.Codespace(), inclusionResult.RawLog(),
		)
	}

	return inclusionResult.Hash(), nil
}

// Helpers

func (b *broadcaster) waitForTxInclusion(ctx context.Context, hash string, timeoutBlockHeight uint64, traceId traceid.TraceId) (rpc.TxResult, error) {
	logger := b.logger.With("tx_hash", hash, "timeout_block_height", timeoutBlockHeight, "trace_id", traceId)
	logger.Debug("polling for tx inclusion")

	ticker := time.NewTicker(b.pollingDelay)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}

		// Determine whether the transaction has expired.
		latestHeight, heightErr := b.nodeClient.LatestBlockHeight(ctx, traceId)
		if heightErr != nil {
			logger.Warn("unable to get latest block height", "error", heightErr)
		}
		expired := heightErr == nil && latestHeight > timeoutBlockHeight

		// Always check for inclusion, even if the transaction has expired.
		txResult, err := b.txClient.Transaction(ctx, hash, traceId)
		if err == nil {
			return txResult, nil
		}

		// The transaction can no longer be included.
		if expired {
			if errors.Is(err, rpc.ErrTransactionNotFound) {
				return nil, ErrTransactionTimedOut
			}

			return nil, fmt.Errorf(
				"unable to determine transaction status after expiration: %w",
				err,
			)
		}

		// Otherwise, continue polling.
		if errors.Is(err, rpc.ErrTransactionNotFound) {
			logger.Debug("transaction not found, will poll again")
			continue
		}

		logger.Warn("unable to poll for tx inclusion, will retry", "error", err)
	}
}
