package tx

import (
	"context"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
	"google.golang.org/grpc"
)

type simulationManager struct {
	txClient rpc.TxClient

	logger *log.Logger
}

func NewSimulationManager(
	conn grpc.ClientConnInterface,
	logger *log.Logger,
) SimulationManager {
	delegate := rpc.NewTxClient(conn, logger)

	s := &simulationManager{
		txClient: delegate,
		logger:   logger.With("module", "cosmos_simulation_manager"),
	}

	return s
}

// SimulationManager

func (s *simulationManager) Simulate(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (rpc.SimulationResult, error) {
	logger := s.logger.With("trace_id", traceId)
	logger.Debug("simulating transaction")

	return s.txClient.Simulate(ctx, txBytes, traceId)
}
