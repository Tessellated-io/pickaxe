package gas

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
)

// Manager is a service that provides information for using gas on chain.
type Manager interface {
	// Gets the gas price and the gas factor for a transaction
	GasParameters(ctx context.Context, traceId traceid.TraceId) (float64, float64, error)
}
