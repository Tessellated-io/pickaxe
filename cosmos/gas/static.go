package gas

import (
	"context"
	"fmt"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

type staticGasManager struct {
	parameters map[string]GasParameters
}

var _ Manager = (*staticGasManager)(nil)

// Initialize a static list of gas parameters. The parameters map is keyed by chain-id.
func NewStaticGasManager(parameters map[string]GasParameters) (Manager, error) {
	// Normalize the input map
	normalizedParameters := make(map[string]GasParameters)
	for rawChainId, params := range parameters {
		chainId, err := types.NewChainId(rawChainId)
		if err != nil {
			return nil, fmt.Errorf("invalid chain id %q provided to static gas manager: %w", rawChainId, err)
		}
		normalizedParameters[chainId.String()] = params.Clone()
	}

	s := &staticGasManager{
		parameters: normalizedParameters,
	}

	return s, nil
}

// GasManager

func (s *staticGasManager) GasParameters(ctx context.Context, chainId types.ChainId, traceId traceid.TraceId) (GasParameters, error) {
	params, found := s.parameters[chainId.String()]
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrNoConfigurationForChainId, chainId)
	}
	return params, nil
}
