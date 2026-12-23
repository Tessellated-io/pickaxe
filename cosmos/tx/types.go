package tx

import (
	"context"

	sdktypes "github.com/cosmos/cosmos-sdk/types"
	"github.com/tessellated-io/pickaxe/traceid"
)

// SimulationManager is a service that can simulate transactions
type SimulationManager interface {
	GasRecommendationForTxBytes(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (uint64, error)
}

type Broadcaster interface {
	SignAndBroadcast(ctx context.Context, msgs []sdktypes.Msg, memo string, traceId traceid.TraceId) error
}
