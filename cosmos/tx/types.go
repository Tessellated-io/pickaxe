package tx

import (
	"context"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/traceid"
)

// Tx is a transaction
type Tx interface {
}

// SimulationManager is a service that can simulate transactions
type SimulationManager interface {
	Simulate(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (rpc.SimulationResult, error)
}
