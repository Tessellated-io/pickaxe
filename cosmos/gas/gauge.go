package gas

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

	// The base amount to raise by, and how much to increaseit by on each failure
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

	// The initial amount to decrease by on successes, and how much it should increase for each subsequent failure
	initialDecreaseFactor float64,
	decreaseFactorIncrease float64,
	decreaseFactorMaximum float64,
) *gauge {
	g := &gauge{
		value: initialValue,

		minimumValue: minimumValue,
		maximumValue: maximumValue,

		consecutiveSuccesses:        0,
		consecutiveSuccessThreshold: consecutiveSuccessThreshold,

		// Negative numbers signify we were not decreasing
		lastSuccessfulValue: nil,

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

	return g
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
		// Save our last good state
		g.lastSuccessfulValue = new(g.value)

		// Update the value
		g.value = boundValue(g.value/g.currentDecreaseFactor, g.minimumValue, g.maximumValue)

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
		if newValue-g.value < g.increaseFactorMinimum {
			newValue = g.value + g.increaseFactorMinimum
		}

		// Only update a last successful value if we actually decreased.
		g.lastSuccessfulValue = nil
		if newValue < g.value {
			g.lastSuccessfulValue = new(g.value)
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
