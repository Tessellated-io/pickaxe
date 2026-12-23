package syncx

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
)

type LazyValue[T any] interface {
	Get(ctx context.Context, traceId traceid.TraceId) (T, error)
}
