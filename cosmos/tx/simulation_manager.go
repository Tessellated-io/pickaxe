package tx

import (
	"context"
	"errors"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type simulationManager struct {
	txClient rpc.TxClient

	logger *log.Logger
}

func NewSimulationManager(
	txClient rpc.TxClient,
	logger *log.Logger,
) SimulationManager {
	s := &simulationManager{
		txClient: txClient,
		logger:   logger.With("module", "cosmos_simulation_manager"),
	}

	return s
}

// SimulationManager

func (s *simulationManager) Simulate(ctx context.Context, traceId traceid.TraceId) (rpc.TxResult, error) {
	logger := s.logger.With("trace_id", traceId)
	logger.Debug("simulating transaction")

	

	return nil, errors.New("todo")
}
