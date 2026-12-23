package tx

import (
	"context"

	sdktypes "github.com/cosmos/cosmos-sdk/types"

	"github.com/tessellated-io/pickaxe/traceid"
)

// SimulationManager is a service that can simulate transactions
type SimulationManager interface {
	GasRecommendationForTxBytes(ctx context.Context, txBytes []byte, gasFactor float64, traceId traceid.TraceId) (uint64, error)
}

// Builder is a service that can build transactions
type Builder interface {
	BuildSignedTransaction(ctx context.Context, msgs []sdktypes.Msg, memo string, timeoutBlockHeight uint64, traceId traceid.TraceId) ([]byte, error)
}

// Broadcaster signs and broadcasts transactions
type Broadcaster interface {
	// SignAndBroadcast broadcasts the given messages in a single transaction, returning the tx hash. The tx hash is only included if the
	// transaction successfully applied to the chain.
	SignAndBroadcast(ctx context.Context, msgs []sdktypes.Msg, memo string, traceId traceid.TraceId) (string, error)
}
