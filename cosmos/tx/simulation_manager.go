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
	logger *log.Logger,
) SimulationManager {

	s := &simulationManager{
		txClient: txClient,
		logger:   logger.With("module", "cosmos_simulation_manager"),
	}

	return s
}

// SimulationManager

func (s *simulationManager) GasRecommendationForTxBytes(
	ctx context.Context,
	txBytes []byte,
	gasFactor float64,
	traceId traceid.TraceId,
) (uint64, error) {
	logger := s.logger.With("gas_factor", gasFactor, "trace_id", traceId)
	if gasFactor <= 0 || math.IsNaN(gasFactor) || math.IsInf(gasFactor, 0) {
		return 0, fmt.Errorf("invalid gas factor: %f", gasFactor)
	}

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
