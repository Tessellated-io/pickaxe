package tx

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
)

// SimulationManager is a service that can simulate transactions
type SimulationManager interface {
	GasRecommendationForTxBytes(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (uint64, error)
}

// Builder is a service that can build transactions
type Builder interface {
}
