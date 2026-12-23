package gas

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

func testChainConfig() *ChainConfig {
	price := testGaugeConfig()
	price.InitialValue = 0

	factor := testGaugeConfig()
	factor.MinimumValue = 1
	factor.MinimumIncrease = 0

	return &ChainConfig{FeeDenom: "uatom", GasPrice: price, GasFactor: factor}
}

func TestNewAdaptiveManager(t *testing.T) {
	config := testChainConfig()
	paddedChainId := " cosmoshub-4 "
	configs := map[string]*ChainConfig{
		paddedChainId: config,
		"other-1":     config,
	}
	manager, err := NewAdaptiveManager(configs)
	require.NoError(t, err)

	// Both chains share the input config. Later edits must leave both gauges unchanged.
	clear(configs)
	config.FeeDenom = "uosmo"
	config.GasPrice.MinimumIncrease = 0.5
	config.GasFactor.MaximumValue = 1.5

	chainId, err := types.NewChainId("cosmoshub-4")
	require.NoError(t, err)
	other, err := types.NewChainId("other-1")
	require.NoError(t, err)
	traceId := traceid.NewTraceId()
	check := func(id types.ChainId, price, factor float64) {
		t.Helper()
		params, err := manager.Parameters(t.Context(), id, traceId)
		require.NoError(t, err)
		require.Equal(t, "uatom", params.Denom())
		require.Equal(t, price, params.GasPrice())
		require.Equal(t, factor, params.GasFactor())
	}

	check(chainId, 0, 1)
	require.NoError(t, manager.SendFeedback(chainId, FeedbackPriceTooLow))
	check(chainId, 0.25, 1)
	require.NoError(t, manager.SendFeedback(chainId, FeedbackGasLimitTooLow))
	check(chainId, 0.25, 2)
	require.NoError(t, manager.SendFeedback(chainId, FeedbackSuccess))
	check(chainId, 0.125, 1)
	check(other, 0, 1)
}

func TestNewAdaptiveManagerInvalidChainIds(t *testing.T) {
	config := testChainConfig()
	manager, err := NewAdaptiveManager(map[string]*ChainConfig{" ": config})
	require.ErrorIs(t, err, types.ErrEmptyChainId)
	require.Nil(t, manager)

	paddedChainId := " chain "
	manager, err = NewAdaptiveManager(map[string]*ChainConfig{"chain": config, paddedChainId: config})
	require.ErrorContains(t, err, "cannot be configured multiple times")
	require.Nil(t, manager)
}

func TestNewAdaptiveManagerNilChainConfig(t *testing.T) {
	manager, err := NewAdaptiveManager(map[string]*ChainConfig{"chain-1": nil})
	require.ErrorContains(t, err, "chain-1")
	require.ErrorContains(t, err, "nil chain config")
	require.Nil(t, manager)
}

func TestNewAdaptiveManagerInvalidConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*ChainConfig)
		want string
	}{
		{"nil price", func(c *ChainConfig) { c.GasPrice = nil }, "gas price: nil gauge config"},
		{"nil factor", func(c *ChainConfig) { c.GasFactor = nil }, "gas factor: nil gauge config"},
		{"denomination", func(c *ChainConfig) { c.FeeDenom = "bad denom" }, "fee denomination"},
		{"price", func(c *ChainConfig) { c.GasPrice.InitialValue = -1 }, "gas price"},
		{"factor", func(c *ChainConfig) { c.GasFactor.InitialValue = 0 }, "gas factor"},
		{"zero factor floor", func(c *ChainConfig) { c.GasFactor = testGaugeConfig() }, "gas factor minimum value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := testChainConfig()
			tc.set(config)
			manager, err := NewAdaptiveManager(map[string]*ChainConfig{
				"valid-1":   testChainConfig(),
				"invalid-1": config,
			})
			require.ErrorContains(t, err, "invalid-1")
			require.ErrorContains(t, err, tc.want)
			require.Nil(t, manager)
		})
	}
}

func TestAdaptiveManagerMissingChain(t *testing.T) {
	manager, err := NewAdaptiveManager(nil)
	require.NoError(t, err)
	chainId, err := types.NewChainId("unknown")
	require.NoError(t, err)
	params, err := manager.Parameters(t.Context(), chainId, traceid.NewTraceId())
	require.ErrorIs(t, err, ErrNoConfigurationForChainId)
	require.Nil(t, params)
	require.ErrorIs(t, manager.SendFeedback(chainId, FeedbackSuccess), ErrNoConfigurationForChainId)
}
