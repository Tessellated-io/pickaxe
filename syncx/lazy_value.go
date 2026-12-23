package syncx

import (
	"context"
	"errors"
	"sync"

	"tailscale.com/util/singleflight"

	"github.com/tessellated-io/pickaxe/traceid"
)

var errAbandoned = errors.New("all callers abandoned fetch")

type lazyValue[T any] struct {
	initialized  bool
	value        T
	fetchFn      func(ctx context.Context, traceId traceid.TraceId) (T, error)
	singleFlight *singleflight.Group[string, T]
	mu           *sync.RWMutex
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
		mu:           &sync.RWMutex{},
	}

	return l
}

// LazyValue

func (l *lazyValue[T]) Get(ctx context.Context, traceId traceid.TraceId) (T, error) {
	// Fast path: if initialized, simply return the value
	value, initialized := l.peek()
	if initialized {
		return value, nil
	}

	// Single flight the fetch
	var zeroT T
	singleFlightKey := "lazy_value_fetch"
	singleFlightFn := func(sharedCtx context.Context) (T, error) {
		// Peek to see if anyone beat us in a race to get single flight to run
		value, initialized := l.peek()
		if initialized {
			return value, nil
		}

		// Otherwise we must fetch
		val, err := l.fetchFn(sharedCtx, traceId)
		if err != nil {
			// If shared context was cancelled, then all callers abandoned this singleflight attempt.
			if sharedCtx.Err() != nil {
				return zeroT, errAbandoned
			}

			// If not initialized, as checked above, l.value is the zero value
			return zeroT, err
		}

		// Initialize the value
		l.initialize(val)

		return val, nil
	}

	// Check that our context isn't complete before initializing the singleflight operation, which prevents needless channel and goroutine
	// allocations.
	if err := ctx.Err(); err != nil {
		return zeroT, err
	}
	resultCh := l.singleFlight.DoChanContext(ctx, singleFlightKey, singleFlightFn)

	// Wait for results or context cancellation
	select {
	case <-ctx.Done():
		return zeroT, ctx.Err()
	case result := <-resultCh:
		val := result.Val
		err := result.Err
		if err == nil {
			return val, nil
		}

		// If an operation joins a tailscale singleflight.Group at the same moment all other callers abandon it, it can receive the group's
		// context error. If we received errAbandoned (indicating all single flight callers abandoned the request) but our context is still
		// alive, retry the fetch.
		if ctx.Err() == nil && errors.Is(err, errAbandoned) {
			return l.Get(ctx, traceId)
		}

		// Otherwise, our context is dead and we were part of the group abandoning the call. Return our context error.
		if errors.Is(err, errAbandoned) {
			return zeroT, ctx.Err()
		}

		return zeroT, result.Err
	}
}

// Helpers

// Returns (value, isInitialized) behind a lock
func (l *lazyValue[T]) peek() (T, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	return l.value, l.initialized
}

// Initializes the value behind a lock
func (l *lazyValue[T]) initialize(value T) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.initialized = true
	l.value = value
}
