package tx

import (
	"context"
	"fmt"
	"math"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/safeconv"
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
) (SimulationManager, error) {
	if gasFactor <= 0 || math.IsNaN(gasFactor) || math.IsInf(gasFactor, 0) {
		return nil, fmt.Errorf("invalid gas factor: %f", gasFactor)
	}

	s := &simulationManager{
		txClient:  txClient,
		gasFactor: gasFactor,
		logger:    logger.With("gas_factor", gasFactor, "module", "cosmos_simulation_manager"),
	}

	return s, nil
}

// SimulationManager

func (s *simulationManager) GasRecommendationForTxBytes(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (uint64, error) {
	logger := s.logger.With("trace_id", traceId)

	result, err := s.txClient.Simulate(ctx, txBytes, traceId)
	if err != nil {
		return 0, err
	}
	simGasUsed := result.GasUsed()

	gasRecommendation, err := safeconv.Float64ToUint64(math.Ceil(float64(simGasUsed) * s.gasFactor))
	if err != nil {
		return 0, fmt.Errorf("unable to scale gas recommendation: %w", err)
	}
	logger.Debug("recommending gas", "simulation_result", simGasUsed, "recommendation", gasRecommendation)

	return gasRecommendation, nil
}
