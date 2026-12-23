package tx

import (
	"context"
	"fmt"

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

func (b *broadcaster) SignAndBroadcast(ctx context.Context, msgs []types.Msg, memo string, traceId traceid.TraceId) (string, error) {
	logger := b.logger.With("msg_count", len(msgs), "trace_id", traceId)
	logger.Debug("signing and broadcasting transaction")

	// Sign the transaction
	signedTransactionBytes, err := b.builder.BuildSignedTransaction(ctx, msgs, memo, traceId)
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
	inclusionResult, err := b.txClient.Transaction(ctx, broadcastResult.Hash(), traceId)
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
