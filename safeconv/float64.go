package safeconv

import (
	"fmt"
	"math"
)

// Float64ToUint64 converts value to a uint64, truncating any fractional
// component toward zero. It returns an error if value is negative,
// non-finite, or exceeds the representable range of uint64.
func Float64ToUint64(value float64) (uint64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("%w: %g", ErrNonFinite, value)
	}
	if value < 0 {
		return 0, fmt.Errorf("%w: %g", ErrNegative, value)
	}
	if value >= 1<<64 {
		return 0, fmt.Errorf("%w: %g", ErrOverflow, value)
	}

	return uint64(value), nil
}
