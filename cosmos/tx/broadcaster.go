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
) Broadcaster {
	b := &broadcaster{
		builder:                  builder,
		nodeClient:               nodeClient,
		txClient:                 txClient,
		pollingDelay:             pollingDelay,
		transactionTimeoutBlocks: transactionTimeoutBlocks,
		logger:                   logger.With("module", "cosmos_tx_broadcaster"),
	}

	return b
}

// Broadcaster

func (b *broadcaster) SignAndBroadcast(ctx context.Context, msgs []types.Msg, memo string, traceId traceid.TraceId) (string, error) {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)
	logger.Debug("signing and broadcasting transaction")

	// Get the current block height
	currentBlockHeight, err := b.nodeClient.LatestBlockHeight(ctx, traceId)
	if err != nil {
		return "", fmt.Errorf("unable to get latest block height to set transaction timeout")
	}
	timeoutBlockHeight := currentBlockHeight + b.transactionTimeoutBlocks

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

	nextPollTime := time.Now()
	for {
		nextPollTime = nextPollTime.Add(b.pollingDelay)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Until(nextPollTime)):
		}

		// Get the latest height
		latestHeight, err := b.nodeClient.LatestBlockHeight(ctx, traceId)
		if err != nil {
			logger.Error("unable to poll for transaction inclusion, could not get latest block height, will retry", "error", err)
			continue
		}
		logger = logger.With("latest_height", latestHeight)

		// Poll for tx inclusion
		txResult, err := b.txClient.Transaction(ctx, hash, traceId)
		if err == nil {
			return txResult, nil
		}

		if errors.Is(err, rpc.ErrTransactionNotFound) {
			if latestHeight > timeoutBlockHeight {
				return nil, ErrTransactionTimedOut
			}

			logger.Debug("transaction not found, will poll again")
			continue
		}
		logger.Error("unable to poll for tx inclusion, will retry", "error", err)
	}
}
