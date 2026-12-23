package tx

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type broadcaster struct {
	builder    Builder
	nodeClient rpc.NodeClient
	txClient   rpc.TxClient

	maxAttempts              uint
	retryDelay               time.Duration
	pollingDelay             time.Duration
	transactionTimeoutBlocks uint64

	logger *log.Logger
}

var _ Broadcaster = (*broadcaster)(nil)

func NewBroadcaster(
	builder Builder,
	nodeClient rpc.NodeClient,
	txClient rpc.TxClient,
	maxAttempts uint,
	retryDelay time.Duration,
	pollingDelay time.Duration,
	transactionTimeoutBlocks uint64,
	logger *log.Logger,
) (Broadcaster, error) {
	if maxAttempts == 0 {
		return nil, errors.New("max attempts must be positive")
	}
	if pollingDelay <= 0 {
		return nil, errors.New("polling delay must be positive")
	}
	if transactionTimeoutBlocks == 0 {
		return nil, errors.New("transaction timeout blocks must be positive")
	}
	if retryDelay <= 0 {
		return nil, errors.New("retry delay must be positive")
	}

	b := &broadcaster{
		builder:                  builder,
		nodeClient:               nodeClient,
		txClient:                 txClient,
		maxAttempts:              maxAttempts,
		retryDelay:               retryDelay,
		pollingDelay:             pollingDelay,
		transactionTimeoutBlocks: transactionTimeoutBlocks,
		logger:                   logger.With("module", "cosmos_tx_broadcaster"),
	}

	return b, nil
}

// Broadcaster

func (b *broadcaster) SignAndBroadcast(ctx context.Context, msgs []types.Msg, memo string, traceId traceid.TraceId) (string, error) {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)

	var i uint
	var err error
	for i = 0; i < b.maxAttempts; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		logger = logger.With("attempt", i+1)
		logger.Debug("signing and broadcasting transaction")

		// Broadcast and return hash if successful
		var txResult rpc.TxResult
		txResult, err = b.signAndBroadcast(ctx, msgs, memo, traceId)
		if err == nil {
			return txResult.Hash(), nil
		}

		// Immediately return for non-retryable errors
		if !isRetryable(txResult, err) {
			return "", err
		}

		// Short circuit if loop is complete
		if i+1 == b.maxAttempts {
			break
		}

		logger.Debug("broadcast failed", "result", txResult, "err", err)
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(b.retryDelay):
		}
	}

	return "", fmt.Errorf("unable to broadcast transaction after %d attempts, last error: %w", b.maxAttempts, err)
}

// Helpers

// Returns the best tx result we have (inclusion>broadcast>nothing) and an error. A nil error indicates the transaction was successfully
// applied
func (b *broadcaster) signAndBroadcast(ctx context.Context, msgs []types.Msg, memo string, traceId traceid.TraceId) (rpc.TxResult, error) {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)

	// Get the current block height
	currentBlockHeight, err := b.nodeClient.LatestBlockHeight(ctx, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to get latest block height to set transaction timeout: %w", preBroadcastError(err))
	}
	timeoutBlockHeight := currentBlockHeight + b.transactionTimeoutBlocks
	if timeoutBlockHeight < currentBlockHeight {
		return nil, errors.New("transaction timeout height overflow")
	}

	// Sign the transaction
	signedTransactionBytes, err := b.builder.BuildSignedTransaction(ctx, msgs, memo, timeoutBlockHeight, traceId)
	if err != nil {
		return nil, preBroadcastError(err)
	}

	// Broadcast the transaction
	broadcastResult, err := b.txClient.Broadcast(ctx, signedTransactionBytes, traceId)
	if err != nil {
		return nil, fmt.Errorf("unable to broadcast transaction: %w", err)
	}
	if !broadcastResult.IsSuccessful() {
		return broadcastResult, fmt.Errorf(
			"unable to broadcast transaction: tx_hash=%s code=%d, codespace=%s, raw_log=%s",
			broadcastResult.Hash(), broadcastResult.Code(), broadcastResult.Codespace(), broadcastResult.RawLog(),
		)
	}
	logger = logger.With("tx_hash", broadcastResult.Hash())
	logger.Debug("transaction broadcasted with hash")

	// Poll for inclusion of transaction
	inclusionResult, err := b.waitForTxInclusion(ctx, broadcastResult.Hash(), timeoutBlockHeight, traceId)
	if err != nil {
		return broadcastResult, fmt.Errorf("unable to get transaction %s status after broadcast: %w", broadcastResult.Hash(), err)
	}
	if !inclusionResult.IsSuccessful() {
		return inclusionResult, fmt.Errorf(
			"transaction failed after inclusion: tx_hash=%s, code=%d, codespace=%s, raw_log=%s",
			inclusionResult.Hash(), inclusionResult.Code(), inclusionResult.Codespace(), inclusionResult.RawLog(),
		)
	}

	return inclusionResult, nil
}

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

var errTransientBeforeBroadcast = errors.New("transient failure before broadcast")

// Mark transient RPC failures only while we know the transaction hasn't been submitted.
// The same status from Broadcast can mean the node accepted the transaction but the response was lost.
func preBroadcastError(err error) error {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded:
		return fmt.Errorf("%w: %w", errTransientBeforeBroadcast, err)
	default:
		return err
	}
}

// A retry builds a new transaction with a fresh sequence. Never rebuild on an
// unknown outcome, including a timeout while polling for inclusion.
func isRetryable(txResult rpc.TxResult, err error) bool {
	if err == nil {
		return false
	}
	if txResult == nil {
		return errors.Is(err, errTransientBeforeBroadcast)
	}
	if txResult.Stage() != rpc.TxStageBroadcast || txResult.Codespace() != sdkerrors.RootCodespace {
		return false
	}

	switch txResult.Code() {
	case sdkerrors.ErrMempoolIsFull.ABCICode(), sdkerrors.ErrTxTimeoutHeight.ABCICode():
		return true
	default:
		return false
	}
}
