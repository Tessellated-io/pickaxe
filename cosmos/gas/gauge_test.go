package gas

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func testGaugeConfig() *GaugeConfig {
	return &GaugeConfig{
		InitialValue:                1,
		MinimumValue:                0,
		MaximumValue:                2,
		ConsecutiveSuccessThreshold: 1,
		InitialIncreaseFactor:       2,
		IncreaseFactorIncrease:      1,
		IncreaseFactorMaximum:       2,
		MinimumIncrease:             0.25,
		InitialDecreaseFactor:       2,
		DecreaseFactorIncrease:      1,
		DecreaseFactorMaximum:       2,
	}
}

func TestGaugeConfig_Clone(t *testing.T) {
	config := testGaugeConfig()
	clone := config.Clone()
	require.Equal(t, config, clone)
	require.NotSame(t, config, clone)

	clone.MinimumIncrease = 0.5
	require.Equal(t, 0.25, config.MinimumIncrease)

	var missing *GaugeConfig
	require.Nil(t, missing.Clone())
}

func TestNewGauge(t *testing.T) {
	// A threshold and growth rates of one allow immediate adjustments at fixed factors.
	config := testGaugeConfig()
	config.InitialValue = 0
	g, err := newGauge(config)
	require.NoError(t, err)
	require.Zero(t, g.current())

	g.success()
	g.failure()
	require.Equal(t, 0.25, g.current())

	// A positive floor allows purely multiplicative increases.
	config.MinimumValue = 1
	config.InitialValue = 2
	config.MinimumIncrease = 0
	g, err = newGauge(config)
	require.NoError(t, err)
	require.Equal(t, 2.0, g.current())
	g.success()
	require.Equal(t, 1.0, g.current())
	g.failure()
	require.Equal(t, 2.0, g.current())
}

func TestNewGaugeInvalidThreshold(t *testing.T) {
	for _, threshold := range []int{-1, 0} {
		config := testGaugeConfig()
		config.ConsecutiveSuccessThreshold = threshold
		g, err := newGauge(config)
		require.ErrorContains(t, err, "consecutive success threshold")
		require.Nil(t, g)
	}
}

func TestNewGaugeInvalidValues(t *testing.T) {
	// Vary one input at a time, including non-finite values for every float.
	for _, tc := range []struct {
		name    string
		set     func(*GaugeConfig, float64)
		invalid []float64
	}{
		{"initial value", func(p *GaugeConfig, v float64) { p.InitialValue = v }, []float64{-1, 3}},
		{"minimum value", func(p *GaugeConfig, v float64) { p.MinimumValue = v }, []float64{-1}},
		{"maximum value", func(p *GaugeConfig, v float64) { p.MaximumValue = v }, []float64{-1, 0}},
		{"minimum increase", func(p *GaugeConfig, v float64) { p.MinimumIncrease = v }, []float64{-1, 0}},
		{"initial increase factor", func(p *GaugeConfig, v float64) { p.InitialIncreaseFactor = v }, []float64{0, 1}},
		{"increase factor growth", func(p *GaugeConfig, v float64) { p.IncreaseFactorIncrease = v }, []float64{0.9}},
		{"maximum increase factor", func(p *GaugeConfig, v float64) { p.IncreaseFactorMaximum = v }, []float64{1.1}},
		{"initial decrease factor", func(p *GaugeConfig, v float64) { p.InitialDecreaseFactor = v }, []float64{0, 1}},
		{"decrease factor growth", func(p *GaugeConfig, v float64) { p.DecreaseFactorIncrease = v }, []float64{0.9}},
		{"maximum decrease factor", func(p *GaugeConfig, v float64) { p.DecreaseFactorMaximum = v }, []float64{1.1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, value := range append(tc.invalid, math.NaN(), math.Inf(1), math.Inf(-1)) {
				config := testGaugeConfig()
				tc.set(config, value)
				g, err := newGauge(config)
				require.ErrorContains(t, err, tc.name, "input %g", value)
				require.Nil(t, g)
			}
		})
	}
}

func TestGaugeConfiguredAdjustments(t *testing.T) {
	config := testGaugeConfig()
	config.MaximumValue = 128
	config.ConsecutiveSuccessThreshold = 2
	config.IncreaseFactorIncrease = 2
	config.IncreaseFactorMaximum = 4
	config.DecreaseFactorIncrease = 1.5
	config.DecreaseFactorMaximum = 3
	g, err := newGauge(config)
	require.NoError(t, err)

	// Increase by factors of 2, 4 and 4.
	for _, want := range []float64{2, 8, 32} {
		g.failure()
		require.Equal(t, want, g.current())
	}

	// Wait for two successes, then decrease by factors of 2, 3 and 3.
	for _, want := range []float64{32, 16, 16.0 / 3, 16.0 / 9} {
		g.success()
		require.InDelta(t, want, g.current(), 1e-12)
	}

	g.failure()
	require.InDelta(t, 16.0/3, g.current(), 1e-12)
}
