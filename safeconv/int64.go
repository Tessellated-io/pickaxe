package safeconv

func Int64ToUint64(v int64) (uint64, error) {
	if v < 0 {
		return 0, ErrNegative
	}

	return uint64(v), nil
}
