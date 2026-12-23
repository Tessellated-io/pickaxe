package gas

import (
	"context"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

// Parameters are parameters for constructing a transaction
type Parameters interface {
	Denom() string
	GasPrice() float64
	GasFactor() float64

	Clone() Parameters
}

// Feedback on gas parameters
type Feedback uint8

// Manager is a service that provides information for using gas on chain.
type Manager interface {
	// Parameters gets parameters for a transaction's gas
	Parameters(ctx context.Context, chainId types.ChainId, traceId traceid.TraceId) (Parameters, error)

	// Provide feedback to the Manager about how the latest gas parameters performed. The gas manager is not thread safe, and does not
	// correlate feedback to a particular set of parameters. Clients must provide a synchronization mechanism.
	SendFeedback(chainId types.ChainId, feedback Feedback) error
}
