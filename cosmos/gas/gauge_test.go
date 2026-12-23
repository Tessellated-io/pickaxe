package gas

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewGauge(t *testing.T) {
	// A threshold and growth rates of one allow immediate adjustments at fixed factors.
	g, err := newGauge(0, 0, 2, 1, 2, 1, 0.25, 2, 2, 1, 2)
	require.NoError(t, err)
	require.Zero(t, g.current())

	g.success()
	g.failure()
	require.Equal(t, 0.25, g.current())

	// A positive floor allows purely multiplicative increases.
	g, err = newGauge(2, 1, 2, 1, 2, 1, 0, 2, 2, 1, 2)
	require.NoError(t, err)
	require.Equal(t, 2.0, g.current())
	g.success()
	require.Equal(t, 1.0, g.current())
	g.failure()
	require.Equal(t, 2.0, g.current())
}

func TestNewGaugeInvalidThreshold(t *testing.T) {
	for _, threshold := range []int{-1, 0} {
		g, err := newGauge(1, 0, 2, threshold, 2, 1, 0.25, 2, 2, 1, 2)
		require.ErrorContains(t, err, "consecutive success threshold")
		require.Nil(t, g)
	}
}

func TestNewGaugeInvalidValues(t *testing.T) {
	// Vary one input at a time, including non-finite values for every float.
	for _, tc := range []struct {
		name    string
		set     func(*gaugeInputs, float64)
		invalid []float64
	}{
		{"initial value", func(p *gaugeInputs, v float64) { p.initial = v }, []float64{-1, 3}},
		{"minimum value", func(p *gaugeInputs, v float64) { p.minimum = v }, []float64{-1}},
		{"maximum value", func(p *gaugeInputs, v float64) { p.maximum = v }, []float64{-1, 0}},
		{"minimum increase", func(p *gaugeInputs, v float64) { p.minimumIncrease = v }, []float64{-1, 0}},
		{"initial increase factor", func(p *gaugeInputs, v float64) { p.increase = v }, []float64{0, 1}},
		{"increase factor growth", func(p *gaugeInputs, v float64) { p.increaseGrowth = v }, []float64{0.9}},
		{"maximum increase factor", func(p *gaugeInputs, v float64) { p.increaseMax = v }, []float64{1.1}},
		{"initial decrease factor", func(p *gaugeInputs, v float64) { p.decrease = v }, []float64{0, 1}},
		{"decrease factor growth", func(p *gaugeInputs, v float64) { p.decreaseGrowth = v }, []float64{0.9}},
		{"maximum decrease factor", func(p *gaugeInputs, v float64) { p.decreaseMax = v }, []float64{1.1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, value := range append(tc.invalid, math.NaN(), math.Inf(1), math.Inf(-1)) {
				p := gaugeInputs{
					initial: 1, minimum: 0, maximum: 2, minimumIncrease: 0.01,
					increase: 1.5, increaseGrowth: 1.2, increaseMax: 2,
					decrease: 1.25, decreaseGrowth: 1.1, decreaseMax: 1.5,
				}
				tc.set(&p, value)
				g, err := newGauge(
					p.initial, p.minimum, p.maximum, 3,
					p.increase, p.increaseGrowth, p.minimumIncrease, p.increaseMax,
					p.decrease, p.decreaseGrowth, p.decreaseMax,
				)
				require.ErrorContains(t, err, tc.name, "input %g", value)
				require.Nil(t, g)
			}
		})
	}
}

type gaugeInputs struct {
	initial, minimum, maximum             float64
	minimumIncrease                       float64
	increase, increaseGrowth, increaseMax float64
	decrease, decreaseGrowth, decreaseMax float64
}
