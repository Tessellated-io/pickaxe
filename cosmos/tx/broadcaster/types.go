package broadcaster

import (
	"context"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/traceid"
)

// Broadcaster is a service that can transmit a transaction and fetch the resulting status
type Broadcaster interface {
	Broadcast(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (rpc.TxResult, error)
	Transaction(ctx context.Context, hash string, traceId traceid.TraceId) (rpc.TxResult, error)
}
