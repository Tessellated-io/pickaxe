package rpc

import "fmt"

type simulationResult struct {
	gasUsed uint64
}

var _ SimulationResult = (*simulationResult)(nil)

func newSimulationResult(
	gasUsed uint64,
) *simulationResult {
	s := &simulationResult{
		gasUsed: gasUsed,
	}

	return s
}

// SimulationResult

func (s *simulationResult) GasUsed() uint64 {
	return s.gasUsed
}

// fmt.Stringer

func (s *simulationResult) String() string {
	return fmt.Sprintf("gas_used=%d", s.gasUsed)
}
