package gas

import (
	"fmt"
	"math"
)

type gauge struct {
	// Current value
	value float64

	// Min/max values for the gauge
	minimumValue float64
	maximumValue float64

	// Consecutive successes, and the threshold at which to start decreasing
	consecutiveSuccesses        int
	consecutiveSuccessThreshold int

	// Last successful value, to revert to when decrementing gauge
	lastSuccessfulValue *float64

	// The base amount to lower by, and how much to increase it by on each success
	decreaseFactorBase     float64
	currentDecreaseFactor  float64
	decreaseFactorIncrease float64
	decreaseFactorMaximum  float64

	// The base amount to raise by, and how much to increase it by on each failure
	increaseFactorBase     float64
	currentIncreaseFactor  float64
	increaseFactorIncrease float64
	increaseFactorMaximum  float64
	minimumIncrease        float64
}

func newGauge(
	initialValue float64,

	// Minimum and maximum values for the gauge
	minimumValue float64,
	maximumValue float64,

	// How many successes to wait for before attempting to lower the gauge
	consecutiveSuccessThreshold int,

	// The initial factor to increase by on failures, and how much it should increase for each subsequent failure
	initialIncreaseFactor float64,
	increaseFactorIncrease float64,
	minimumIncrease float64,
	increaseFactorMaximum float64,

	// The initial factor to decrease by on successes, and how much it should increase for each subsequent success
	initialDecreaseFactor float64,
	decreaseFactorIncrease float64,
	decreaseFactorMaximum float64,
) (*gauge, error) {
	if !isFinite(minimumValue) || minimumValue < 0 {
		return nil, fmt.Errorf("minimum value must be finite and nonnegative: %g", minimumValue)
	}
	if !isFinite(maximumValue) || maximumValue <= minimumValue {
		return nil, fmt.Errorf("maximum value must be finite and greater than %g: %g", minimumValue, maximumValue)
	}
	if !isFinite(initialValue) || initialValue < minimumValue || initialValue > maximumValue {
		return nil, fmt.Errorf("initial value must be in [%g, %g]: %g", minimumValue, maximumValue, initialValue)
	}
	if consecutiveSuccessThreshold < 1 {
		return nil, fmt.Errorf("consecutive success threshold must be positive: %d", consecutiveSuccessThreshold)
	}

	// Multiplication alone cannot raise a gauge from zero.
	if !isFinite(minimumIncrease) || minimumIncrease < 0 {
		return nil, fmt.Errorf("minimum increase must be finite and nonnegative: %g", minimumIncrease)
	}
	if minimumValue == 0 && minimumIncrease == 0 {
		return nil, fmt.Errorf("minimum increase must be positive when the minimum value is zero")
	}

	if err := validateFactors("increase", initialIncreaseFactor, increaseFactorIncrease, increaseFactorMaximum); err != nil {
		return nil, err
	}
	if err := validateFactors("decrease", initialDecreaseFactor, decreaseFactorIncrease, decreaseFactorMaximum); err != nil {
		return nil, err
	}

	g := &gauge{
		value: initialValue,

		minimumValue: minimumValue,
		maximumValue: maximumValue,

		consecutiveSuccesses:        0,
		consecutiveSuccessThreshold: consecutiveSuccessThreshold,

		increaseFactorBase:     initialIncreaseFactor,
		currentIncreaseFactor:  initialIncreaseFactor,
		increaseFactorIncrease: increaseFactorIncrease,
		increaseFactorMaximum:  increaseFactorMaximum,
		minimumIncrease:        minimumIncrease,

		decreaseFactorBase:     initialDecreaseFactor,
		currentDecreaseFactor:  initialDecreaseFactor,
		decreaseFactorIncrease: decreaseFactorIncrease,
		decreaseFactorMaximum:  decreaseFactorMaximum,
	}

	return g, nil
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
	g.currentIncreaseFactor = g.increaseFactorBase

	// If above threshold, try to lower
	if g.consecutiveSuccesses >= g.consecutiveSuccessThreshold {
		// Update the value
		g.lastSuccessfulValue = nil
		newValue := boundValue(g.value/g.currentDecreaseFactor, g.minimumValue, g.maximumValue)
		if newValue < g.value {
			g.lastSuccessfulValue = new(g.value)
		}
		g.value = newValue

		// Update the current lower factor
		g.currentDecreaseFactor = boundValue(g.currentDecreaseFactor*g.decreaseFactorIncrease, g.decreaseFactorBase, g.decreaseFactorMaximum)
	}
}

func (g *gauge) failure() {
	// Set consecutive successes back to 0
	g.consecutiveSuccesses = 0

	// Reset the lowering factor to the base
	g.currentDecreaseFactor = g.decreaseFactorBase

	// If we were testing a lower value, reset to the last good value
	if g.lastSuccessfulValue != nil {
		g.value = *g.lastSuccessfulValue
	} else {
		// Not testing a new value, so increase the guarge. Make sure we have a minimum increase, otherwise we might get stuck on 0.
		newValue := g.value * g.currentIncreaseFactor
		if newValue-g.value < g.minimumIncrease {
			newValue = g.value + g.minimumIncrease
		}

		g.value = boundValue(newValue, g.minimumValue, g.maximumValue)

		// Update the increase factor for next time
		g.currentIncreaseFactor = boundValue(g.currentIncreaseFactor*g.increaseFactorIncrease, g.increaseFactorBase, g.increaseFactorMaximum)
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
