package tx

import (
	"context"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type simulationManager struct {
	txClient  rpc.TxClient
	gasFactor float64

	logger *log.Logger
}

// NewSimulation manager creates a new simulation manager.
// gasFactor is the amount to scale the simulation result's gas by.
func NewSimulationManager(
	txClient rpc.TxClient,
	gasFactor float64,
	logger *log.Logger,
) SimulationManager {
	s := &simulationManager{
		txClient:  txClient,
		gasFactor: gasFactor,
		logger:    logger.With("gas_factor", gasFactor, "module", "cosmos_simulation_manager"),
	}

	return s
}

// SimulationManager

func (s *simulationManager) GasRecommendationForTxBytes(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (uint64, error) {
	logger := s.logger.With("trace_id", traceId)

	result, err := s.txClient.Simulate(ctx, txBytes, traceId)
	if err != nil {
		return 0, err
	}
	simGasUsed := result.GasUsed()

	gasRecommendation := uint64(float64(simGasUsed) * s.gasFactor)
	logger.Debug("recommending gas", "simulation_result", simGasUsed, "recommendation", gasRecommendation)

	return gasRecommendation, nil
}
