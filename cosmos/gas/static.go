package gas

import (
	"context"
	"fmt"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

type staticManager struct {
	parameters map[string]Parameters
}

var _ Manager = (*staticManager)(nil)

// Initialize a static list of gas parameters. The parameters map is keyed by chain-id.
func NewStaticManager(parameters map[string]Parameters) (Manager, error) {
	// Normalize the input map
	normalizedParameters := make(map[string]Parameters)
	for rawChainId, params := range parameters {
		chainId, err := types.NewChainId(rawChainId)
		if err != nil {
			return nil, fmt.Errorf("invalid chain id %q provided to static gas manager: %w", rawChainId, err)
		}

		// Reject duplicated chain ids
		_, found := normalizedParameters[chainId.String()]
		if found {
			return nil, fmt.Errorf("chain-id %q cannot be configured multiple times", chainId)
		}

		// Reject nil parameters
		if params == nil {
			return nil, fmt.Errorf("nil gas parameters for chain id %q", chainId)
		}

		normalizedParameters[chainId.String()] = params.Clone()
	}

	s := &staticManager{
		parameters: normalizedParameters,
	}

	return s, nil
}

// GasManager

func (s *staticManager) Parameters(ctx context.Context, chainId types.ChainId, traceId traceid.TraceId) (Parameters, error) {
	params, found := s.parameters[chainId.String()]
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrNoConfigurationForChainId, chainId)
	}
	return params, nil
}

func (s *staticManager) SendFeedback(chainId types.ChainId, feedback Feedback) error {
	// Intentional no-op, staticManager does not adjust itself.
	return nil
}
