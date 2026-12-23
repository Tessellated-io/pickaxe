package gas

import (
	"context"
	"fmt"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

type chainConfig struct {
	feeDenom       string
	gasFactorGauge *gauge
	gasPriceGauce  *gauge
}

type adaptiveManager struct {
	chainConfigs map[string]*chainConfig
}

var _ Manager = (*adaptiveManager)(nil)

func NewAdaptiveManager() Manager {
	g := &adaptiveManager{}

	return g
}

// Manager

func (a *adaptiveManager) Parameters(ctx context.Context, chainId types.ChainId, traceId traceid.TraceId) (Parameters, error) {
	chainConfig, found := a.chainConfigs[chainId.String()]
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrNoConfigurationForChainId, chainId)
	}

	return NewParameters(chainConfig.gasPriceGauce.current(), chainConfig.gasFactorGauge.current(), chainConfig.feeDenom), nil
}

func (a *adaptiveManager) SendFeedback(chainId types.ChainId, feedback Feedback) error {
	chainConfig, found := a.chainConfigs[chainId.String()]
	if !found {
		return fmt.Errorf("%w: %s", ErrNoConfigurationForChainId, chainId)
	}

	switch feedback {
	case FeedbackSuccess:
		chainConfig.gasFactorGauge.success()
		chainConfig.gasPriceGauce.success()
	case FeedbackGasLimitTooLow:
		chainConfig.gasFactorGauge.failure()
	case FeedbackPriceTooLow:
		chainConfig.gasPriceGauce.failure()
	case FeedbackUnknown:
		fallthrough
	default:
		return fmt.Errorf("cannot handle feedback type %s", feedback)
	}

	return nil
}
