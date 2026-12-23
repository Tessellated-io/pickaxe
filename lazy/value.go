// Package lazy provides concurrency-safe, on-demand initialization.
package lazy

import (
	"context"
	"errors"

	tslazy "tailscale.com/types/lazy"
	"tailscale.com/util/singleflight"
)

// Value caches the first successful fetch, including a zero value.
// Its zero value is ready to use. A Value must not be copied after first use.
type Value[T any] struct {
	value tslazy.SyncValue[T]
	group singleflight.Group[struct{}, T]
}

// NewValue returns an empty Value.
func NewValue[T any]() *Value[T] {
	return &Value[T]{}
}

var errAbandoned = errors.New("all callers canceled the fetch")

// Get returns the cached value or shares one fetch among concurrent callers.
// Errors are shared with current callers but are never cached. All callers
// must supply equivalent fetch functions and treat the result as shared.
//
// A cache hit returns immediately, even if ctx is canceled. On a miss, each
// caller can stop waiting independently. The fetch context is canceled when
// all callers leave. It does not inherit caller deadlines or context values.
func (v *Value[T]) Get(ctx context.Context, fetch func(context.Context) (T, error)) (T, error) {
	var zero T
	for {
		if value, ok := v.value.Peek(); ok {
			return value, nil
		}
		if err := ctx.Err(); err != nil {
			return zero, err
		}

		results := v.group.DoChanContext(ctx, struct{}{}, func(sharedCtx context.Context) (T, error) {
			// Another fetch may have finished between Peek and joining the group.
			if value, ok := v.value.Peek(); ok {
				return value, nil
			}

			value, err := fetch(sharedCtx)
			if err != nil {
				if sharedCtx.Err() != nil {
					return zero, errAbandoned
				}
				return zero, err
			}
			v.value.Set(value)
			return value, nil
		})

		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case result := <-results:
			// A new caller can join a canceled fetch while it is winding down.
			// Give that caller a fresh attempt with a live context.
			if result.Err == errAbandoned {
				continue
			}
			return result.Val, result.Err
		}
	}
}
