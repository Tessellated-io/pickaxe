package gas

import (
	"context"
	"fmt"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

type staticGasManager struct {
	gasPrices  map[types.ChainId]float64
	gasFactors map[types.ChainId]float64
	feeDenoms  map[types.ChainId]string
}

var _ Manager = (*staticGasManager)(nil)

func NewStaticGasManager(
	gasPrices map[types.ChainId]float64,
	gasFactors map[types.ChainId]float64,
	feeDenoms map[types.ChainId]string,
) Manager {
	s := &staticGasManager{
		gasPrices:  gasPrices,
		gasFactors: gasFactors,
		feeDenoms:  feeDenoms,
	}

	return s
}

// GasManager

func (s *staticGasManager) GasParameters(ctx context.Context, chainId types.ChainId, traceId traceid.TraceId) (GasParameters, error) {
	gasPrice, found := s.gasPrices[chainId]
	if !found {
		return nil, fmt.Errorf("no gas price set for chain id %q", chainId)
	}
	gasFactor, found := s.gasFactors[chainId]
	if !found {
		return nil, fmt.Errorf("no gas factor set for chain id %q", chainId)
	}
	feeDenom, found := s.feeDenoms[chainId]
	if !found {
		return nil, fmt.Errorf("no fee denom set for chain id %q", chainId)
	}

	params := NewGasParameters(gasPrice, gasFactor, feeDenom)
	return params, nil
}
