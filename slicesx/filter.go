package slicesx

// Filter returns a new slice containing the elements of s for which keep
// returns true. It calls keep once per element in order. A nil input returns
// nil. A non-nil input with no matches returns a non-nil empty slice.
func Filter[S ~[]E, E any](s S, keep func(E) bool) S {
	if s == nil {
		return nil
	}

	result := S{}
	for _, v := range s {
		if keep(v) {
			result = append(result, v)
		}
	}

	return result
}
