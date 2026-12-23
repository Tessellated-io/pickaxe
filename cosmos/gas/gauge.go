package gas

import (
	"fmt"
	"math"
)

// GaugeConfig controls how a gas price or gas factor adapts to feedback.
type GaugeConfig struct {
	InitialValue float64
	MinimumValue float64
	MaximumValue float64

	// Number of consecutive successes before the first decrease.
	ConsecutiveSuccessThreshold int

	// After a failed decrease the gauge restores the last successful value.
	// Otherwise it increases by at least MinimumIncrease, up to MaximumValue.
	// Each increase multiplies the factor by IncreaseFactorIncrease up to its maximum.
	InitialIncreaseFactor  float64
	IncreaseFactorIncrease float64
	IncreaseFactorMaximum  float64
	MinimumIncrease        float64

	// Each decrease divides the value by the current decrease factor, then
	// multiplies that factor by DecreaseFactorIncrease up to its maximum.
	InitialDecreaseFactor  float64
	DecreaseFactorIncrease float64
	DecreaseFactorMaximum  float64
}

// Clone returns an independent copy of the config, or nil for a nil receiver.
func (c *GaugeConfig) Clone() *GaugeConfig {
	if c == nil {
		return nil
	}

	clone := *c
	return &clone
}

// Validate checks the initial value, bounds and adjustment factors.
func (c *GaugeConfig) Validate() error {
	if c == nil {
		return fmt.Errorf("nil gauge config")
	}
	if !isFinite(c.MinimumValue) || c.MinimumValue < 0 {
		return fmt.Errorf("minimum value must be finite and nonnegative: %g", c.MinimumValue)
	}
	if !isFinite(c.MaximumValue) || c.MaximumValue <= c.MinimumValue {
		return fmt.Errorf("maximum value must be finite and greater than %g: %g", c.MinimumValue, c.MaximumValue)
	}
	if !isFinite(c.InitialValue) || c.InitialValue < c.MinimumValue || c.InitialValue > c.MaximumValue {
		return fmt.Errorf("initial value must be in [%g, %g]: %g", c.MinimumValue, c.MaximumValue, c.InitialValue)
	}
	if c.ConsecutiveSuccessThreshold < 1 {
		return fmt.Errorf("consecutive success threshold must be positive: %d", c.ConsecutiveSuccessThreshold)
	}

	// Multiplication alone cannot raise a gauge from zero.
	if !isFinite(c.MinimumIncrease) || c.MinimumIncrease < 0 {
		return fmt.Errorf("minimum increase must be finite and nonnegative: %g", c.MinimumIncrease)
	}
	if c.MinimumValue == 0 && c.MinimumIncrease == 0 {
		return fmt.Errorf("minimum increase must be positive when the minimum value is zero")
	}

	if err := validateFactors("increase", c.InitialIncreaseFactor, c.IncreaseFactorIncrease, c.IncreaseFactorMaximum); err != nil {
		return err
	}
	if err := validateFactors("decrease", c.InitialDecreaseFactor, c.DecreaseFactorIncrease, c.DecreaseFactorMaximum); err != nil {
		return err
	}

	return nil
}

type gauge struct {
	config                *GaugeConfig
	value                 float64
	consecutiveSuccesses  int
	lastSuccessfulValue   *float64
	currentIncreaseFactor float64
	currentDecreaseFactor float64
}

func newGauge(config *GaugeConfig) (*gauge, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &gauge{
		config:                config.Clone(),
		value:                 config.InitialValue,
		currentIncreaseFactor: config.InitialIncreaseFactor,
		currentDecreaseFactor: config.InitialDecreaseFactor,
	}, nil
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func validateFactors(direction string, initial, growth, maximum float64) error {
	if !isFinite(initial) || initial <= 1 {
		return fmt.Errorf("initial %s factor must be finite and greater than one: %g", direction, initial)
	}
	if !isFinite(growth) || growth < 1 {
		return fmt.Errorf("%s factor growth must be finite and at least one: %g", direction, growth)
	}
	if !isFinite(maximum) || maximum < initial {
		return fmt.Errorf("maximum %s factor must be finite and at least %g: %g", direction, initial, maximum)
	}
	return nil
}

func (g *gauge) current() float64 {
	return g.value
}

func (g *gauge) success() {
	// Increment consecutive successes
	g.consecutiveSuccesses++

	// Reset the increase factor to base
	g.currentIncreaseFactor = g.config.InitialIncreaseFactor

	// If above threshold, try to lower
	if g.consecutiveSuccesses >= g.config.ConsecutiveSuccessThreshold {
		// Update the value
		g.lastSuccessfulValue = nil
		newValue := boundValue(g.value/g.currentDecreaseFactor, g.config.MinimumValue, g.config.MaximumValue)
		if newValue < g.value {
			g.lastSuccessfulValue = new(g.value)
		}
		g.value = newValue

		// Update the current lower factor
		g.currentDecreaseFactor = boundValue(
			g.currentDecreaseFactor*g.config.DecreaseFactorIncrease,
			g.config.InitialDecreaseFactor,
			g.config.DecreaseFactorMaximum,
		)
	}
}

func (g *gauge) failure() {
	// Set consecutive successes back to 0
	g.consecutiveSuccesses = 0

	// Reset the lowering factor to the base
	g.currentDecreaseFactor = g.config.InitialDecreaseFactor

	// If we were testing a lower value, reset to the last good value
	if g.lastSuccessfulValue != nil {
		g.value = *g.lastSuccessfulValue
	} else {
		// Not testing a new value, so increase the gauge. Make sure we have a minimum increase, otherwise we might get stuck on 0.
		newValue := g.value * g.currentIncreaseFactor
		if newValue-g.value < g.config.MinimumIncrease {
			newValue = g.value + g.config.MinimumIncrease
		}

		g.value = boundValue(newValue, g.config.MinimumValue, g.config.MaximumValue)

		// Update the increase factor for next time
		g.currentIncreaseFactor = boundValue(
			g.currentIncreaseFactor*g.config.IncreaseFactorIncrease,
			g.config.InitialIncreaseFactor,
			g.config.IncreaseFactorMaximum,
		)
	}

	// Reset stat for testing a lower value
	g.lastSuccessfulValue = nil
}

func boundValue(v, min, max float64) float64 {
	bounded := v
	if v < min {
		bounded = min
	}
	if v > max {
		bounded = max
	}
	return bounded
}
