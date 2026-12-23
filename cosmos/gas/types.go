package gas

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
)

// GasParameters are parameters for constructing a transaction
type GasParameters interface {
	Denom() string
	GasPrice() float64
	GasFactor() float64
}

// Manager is a service that provides information for using gas on chain.
type Manager interface {
	// GasParameters gets parameters for a transaction's gas
	GasParameters(ctx context.Context, traceId traceid.TraceId) (GasParameters, error)
}
