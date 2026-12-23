package tx

import (
	"context"
	"fmt"
	"time"

	"github.com/cosmos/cosmos-sdk/types"
	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type broadcaster struct {
	txClient rpc.TxClient
	builder  Builder

	logger *log.Logger
}

var _ Broadcaster = (*broadcaster)(nil)

func NewBroadcaster(
	builder Builder,
	txClient rpc.TxClient,
	logger *log.Logger,
) Broadcaster {
	b := &broadcaster{
		builder:  builder,
		txClient: txClient,
		logger:   logger.With("module", "cosmos_tx_broadcaster"),
	}

	return b
}

// Broadcaster

func (b *broadcaster) SignAndBroadcast(ctx context.Context, msgs []types.Msg, memo string, traceId traceid.TraceId) error {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)
	logger.Debug("signing and broadcasting transaction")

	// Sign the transaction
	signedTransactionBytes, err := b.builder.SignedTransactionBytes(ctx, msgs, memo, traceId)
	if err != nil {
		return err
	}

	// Broadcast the transaction
	broadcastResult, err := b.txClient.Broadcast(ctx, signedTransactionBytes, traceId)
	if err != nil {
		return fmt.Errorf("unable to broadcast transaction: %w", err)
	}
	if !broadcastResult.IsSuccessful() {
		return fmt.Errorf(
			"unable to broadcast transaction: code=%d, codespace=%s, raw_log=%s",
			broadcastResult.Code(), broadcastResult.Codespace(), broadcastResult.RawLog(),
		)
	}
	logger = logger.With("tx_hash", broadcastResult.Hash())
	logger.Debug("transaction broadcasted with hash")

	// Poll for inclusion of transaction
	inclusionResult, err := b.pollForInclusion(ctx, broadcastResult.Hash(), traceId)
	if err != nil {
		return fmt.Errorf("unable to get transaction status after broadcast: %w", err)
	}
	if !inclusionResult.IsSuccessful() {
		return fmt.Errorf(
			"transaction failed after inclusion: code=%d, codespace=%s, raw_log=%s",
			inclusionResult.Code(), inclusionResult.Codespace(), inclusionResult.RawLog(),
		)
	}

	return nil
}

// Helpers

func (b *broadcaster) pollForInclusion(ctx context.Context, hash string, traceId traceid.TraceId) (rpc.TxResult, error) {
	logger := b.logger.With("tx_hash", "trace_id", traceId)
	logger.Debug("polling for tx inclusion")

	nextPollTime := time.Now()
	var err error
	for i := 0; i < p.maxAttempts; i++ {
		logger := logger.With("attempt", i+1)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Until(nextPollTime)):
		}

		nextPollTime = nextPollTime.Add(p.pollDelay)
		logger.Debug("polling for transaction")

		var txResult rpc.TxResult
		txResult, err = p.delegate.Transaction(ctx, hash, traceId)
		if err == nil {
			logger.Debug("settled transaction found from latest poll attempt")
			return txResult, err
		}
		logger = logger.With("error", err)

		if i+1 != p.maxAttempts {
			logger.Debug("all poll attempts exhausted")
		}
		logger.Debug("got error polling for transaction, will try again")
	}
	return nil, fmt.Errorf("all polling attempts to get transaction were exhausted, last error: %w", err)
}
