package safeconv

import "fmt"

// Int64ToUint64 converts value to a uint64.
// It returns an error if value is negative.
func Int64ToUint64(v int64) (uint64, error) {
	if v < 0 {
		return 0, fmt.Errorf("%w: %d", ErrNegative, v)
	}

	return uint64(v), nil
}
