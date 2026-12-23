package gas

type gauge struct {
	// Current value
	value float64

	// Consecutive successes, and the threshold at which to start decreasing
	consecutiveSuccesses        int
	consecutiveSuccessThreshold int

	// Last successful value, to revert to when decrementing gauge
	lastSuccessfulValue float64

	// The base amount to lower by, and how much to increase it by on each success
	decreaseFactorBase     float64
	currentDecreaseFactor  float64
	decreaseFactorIncrease float64

	// The base amount to raise by, and how much to increaseit by on each failure
	increaseFactorBase     float64
	currentIncreaseFactor  float64
	increaseFactorIncrease float64
}

func newGauge(
	initialValue float64,

	// How many successes to wait for before attempting to lower the gauge
	consecutiveSuccessThreshold int,

	// The initial factor to increase by on failures, and how much it should increase for each subsequent failure
	initialIncreaseFactor float64,
	increaseFactorIncrease float64,

	// The initial amount to decrease by on successes, and how much it should increase for each subsequent failure
	initialDecreaseFactor float64,
	decreaseFactorIncrease float64,
) *gauge {
	g := &gauge{
		value: initialValue,

		consecutiveSuccesses:        0,
		consecutiveSuccessThreshold: consecutiveSuccessThreshold,

		// Negative numbers signify we were not decreasing
		lastSuccessfulValue: -1,

		increaseFactorBase:     initialIncreaseFactor,
		currentIncreaseFactor:  initialIncreaseFactor,
		increaseFactorIncrease: increaseFactorIncrease,

		decreaseFactorBase:     initialDecreaseFactor,
		currentDecreaseFactor:  initialDecreaseFactor,
		decreaseFactorIncrease: decreaseFactorIncrease,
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
		g.lastSuccessfulValue = g.value

		// Update the value
		g.value /= g.currentDecreaseFactor

		// Update the current lower factor
		g.currentDecreaseFactor *= g.decreaseFactorIncrease
	}
}

func (g *gauge) failure() {
	// Set consecutive successes back to 0
	g.consecutiveSuccesses = 0

	// Reset the lowering factor to the base
	g.currentDecreaseFactor = g.decreaseFactorBase

	// If we were testing a lower value, reset to the last good value
	if g.lastSuccessfulValue > 0 {
		g.value = g.lastSuccessfulValue
	} else {
		// Not testing a new value, so increase the guarge
		g.value *= g.currentIncreaseFactor

		// Update the increase factor for next time
		g.currentIncreaseFactor *= g.increaseFactorIncrease
	}

	// Reset stat for testing a lower value
	g.lastSuccessfulValue = -1
}
