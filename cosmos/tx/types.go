package tx

import (
	"context"

	sdktypes "github.com/cosmos/cosmos-sdk/types"
<<<<<<< HEAD
=======

>>>>>>> origin/main
	"github.com/tessellated-io/pickaxe/traceid"
)

// SimulationManager is a service that can simulate transactions
type SimulationManager interface {
	GasRecommendationForTxBytes(ctx context.Context, txBytes []byte, gasFactor float64, traceId traceid.TraceId) (uint64, error)
}

// Builder is a service that can build transactions
type Builder interface {
	BuildSignedTransaction(ctx context.Context, msgs []sdktypes.Msg, memo string, traceId traceid.TraceId) ([]byte, error)
}

type Broadcaster interface {
	SignAndBroadcast(ctx context.Context, msgs []sdktypes.Msg, memo string, traceId traceid.TraceId) error
}
