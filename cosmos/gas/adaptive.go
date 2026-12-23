package gas

import (
	"context"
	"fmt"

	sdktypes "github.com/cosmos/cosmos-sdk/types"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

// ChainConfig configures the two independent gauges for one chain.
type ChainConfig struct {
	FeeDenom string
	GasPrice *GaugeConfig
	// GasFactor must have a strictly positive minimum for simulation.
	GasFactor *GaugeConfig
}

type chainState struct {
	feeDenom  string
	gasPrice  *gauge
	gasFactor *gauge
}

func newChainState(config *ChainConfig) (*chainState, error) {
	if config == nil {
		return nil, fmt.Errorf("nil chain config")
	}
	if err := sdktypes.ValidateDenom(config.FeeDenom); err != nil {
		return nil, fmt.Errorf("invalid fee denomination: %w", err)
	}

	price, err := newGauge(config.GasPrice)
	if err != nil {
		return nil, fmt.Errorf("invalid gas price: %w", err)
	}

	factor, err := newGauge(config.GasFactor)
	if err != nil {
		return nil, fmt.Errorf("invalid gas factor: %w", err)
	}
	if config.GasFactor.MinimumValue <= 0 {
		return nil, fmt.Errorf("gas factor minimum value must be positive: %g", config.GasFactor.MinimumValue)
	}

	return &chainState{
		feeDenom:  config.FeeDenom,
		gasPrice:  price,
		gasFactor: factor,
	}, nil
}

type adaptiveManager struct {
	chainStates map[string]*chainState
}

var _ Manager = (*adaptiveManager)(nil)

// NewAdaptiveManager initializes independent gas price and gas factor gauges keyed by chain ID.
// A nil map configures no chains. Each entry must supply both gauges.
// The manager copies the settings during construction.
func NewAdaptiveManager(configs map[string]*ChainConfig) (Manager, error) {
	states := make(map[string]*chainState, len(configs))
	for rawChainId, config := range configs {
		chainId, err := types.NewChainId(rawChainId)
		if err != nil {
			return nil, fmt.Errorf("invalid chain id %q provided to adaptive gas manager: %w", rawChainId, err)
		}

		key := chainId.String()
		if _, found := states[key]; found {
			return nil, fmt.Errorf("chain-id %q cannot be configured multiple times", key)
		}

		state, err := newChainState(config)
		if err != nil {
			return nil, fmt.Errorf("invalid gas config for chain %q: %w", key, err)
		}
		states[key] = state
	}

	return &adaptiveManager{chainStates: states}, nil
}

// Manager

func (a *adaptiveManager) Parameters(ctx context.Context, chainId types.ChainId, traceId traceid.TraceId) (Parameters, error) {
	state, found := a.chainStates[chainId.String()]
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrNoConfigurationForChainId, chainId)
	}

	return NewParameters(state.gasPrice.current(), state.gasFactor.current(), state.feeDenom), nil
}

func (a *adaptiveManager) SendFeedback(chainId types.ChainId, feedback Feedback) error {
	state, found := a.chainStates[chainId.String()]
	if !found {
		return fmt.Errorf("%w: %s", ErrNoConfigurationForChainId, chainId)
	}

	switch feedback {
	case FeedbackSuccess:
		state.gasFactor.success()
		state.gasPrice.success()
	case FeedbackGasLimitTooLow:
		state.gasFactor.failure()
	case FeedbackPriceTooLow:
		state.gasPrice.failure()
	case FeedbackUnknown:
		fallthrough
	default:
		return fmt.Errorf("cannot handle feedback type %s", feedback)
	}

	return nil
}
