package safeconv

import (
	"fmt"
	"math"
)

func Float64ToUint64(value float64) (uint64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("%w: %f", ErrNegative, value)
	}

	if value < 0 || value >= 1<<64 {
		return 0, fmt.Errorf("%w: %f", ErrOverflow, value)
	}

	return uint64(value), nil
}
