package tx

import (
	"context"

	"github.com/tessellated-io/fractal/core/traceid"
	"github.com/tessellated-io/pickaxe/cosmos/rpc"
)

// Tx is a transaction
type Tx interface {
}

// SimulationManager is a service that can simulate transactions
type SimulationManager interface {
	Simulate(ctx context.Context, traceId traceid.TraceId) (rpc.TxResult, error)
}
