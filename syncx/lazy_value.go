package syncx

import (
	"context"

	"tailscale.com/util/singleflight"

	"github.com/tessellated-io/pickaxe/traceid"
)

type lazyValue[T any] struct {
	initialized  bool
	value        T
	fetchFn      func(ctx context.Context, traceId traceid.TraceId) (T, error)
	singleFlight *singleflight.Group[string, T]
}

var _ LazyValue[any] = (*lazyValue[any])(nil)

func NewLazyValue[T any](
	fetchFn func(ctx context.Context, traceId traceid.TraceId) (T, error),
) LazyValue[T] {
	var zeroT T
	l := &lazyValue[T]{
		initialized:  false,
		value:        zeroT,
		fetchFn:      fetchFn,
		singleFlight: &singleflight.Group[string, T]{},
	}

	return l
}

// LazyValue

func (l *lazyValue[T]) Get(ctx context.Context, traceId traceid.TraceId) (T, error) {
	var zeroT T

	// Single flight the fetch
	singleFlightKey := "lazy_value_fetch"
	singleFlightFn := func(ctx context.Context) (T, error) {
		// Peek to see if anyone beat us in a race
		if l.initialized {
			return l.value, nil
		}

		// Otherwise we must fetch
		val, err := l.fetchFn(ctx, traceId)
		if err != nil {
			// If not initialized, as checked above, l.value is the zero value
			return zeroT, err
		}

		// Initialize the value
		l.value = val
		l.initialized = true

		return l.value, nil
	}
	resultCh := l.singleFlight.DoChanContext(ctx, singleFlightKey, singleFlightFn)

	// Wait for results or context cancellation
	select {
	case <-ctx.Done():
		return zeroT, ctx.Err()
	case result := <-resultCh:
		return result.Val, result.Err
	}
}
