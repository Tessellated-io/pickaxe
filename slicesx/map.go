package slicesx

// Map returns a new slice containing the result of applying f to
// each element of s in order. It preserves the length and nilness
// of s. A nil input returns nil.
func Map[T, U any](s []T, f func(T) U) []U {
	if s == nil {
		return nil
	}

	result := make([]U, len(s))
	for i, v := range s {
		result[i] = f(v)
	}

	return result
}
