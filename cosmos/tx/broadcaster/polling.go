package broadcaster

import (
	"context"
	"fmt"
	"time"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type pollingBroadcaster struct {
	delegate Broadcaster

	maxAttempts int
	pollDelay   time.Duration

	logger *log.Logger
}

var _ Broadcaster = (*pollingBroadcaster)(nil)

func NewPollingBroadcaster(
	delegate Broadcaster,
	maxAttempts int,
	pollDelay time.Duration,
	logger *log.Logger,
) Broadcaster {
	p := &pollingBroadcaster{
		delegate: delegate,

		maxAttempts: maxAttempts,
		pollDelay:   pollDelay,

		logger: logger.With("max_attempts", maxAttempts, "module", "cosmos_tx_polling_broadcaster"),
	}

	return p
}

// Broadcaster

func (p *pollingBroadcaster) Broadcast(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (rpc.TxResult, error) {
	// Pass through, there's no polling to be done on initial broadcast.
	return p.delegate.Broadcast(ctx, txBytes, traceId)
}

func (p *pollingBroadcaster) Transaction(ctx context.Context, hash string, traceId traceid.TraceId) (rpc.TxResult, error) {
	logger := p.logger.With("trace_id", traceId)

	nextPollTime := time.Now()
	var err error
	for i := 0; i < p.maxAttempts; i++ {
		logger := logger.With("attempt", i+1)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Until(nextPollTime)):
		}

		nextPollTime = nextPollTime.Add(p.pollDelay)
		logger.Debug("polling for transaction")

		var txResult rpc.TxResult
		txResult, err = p.delegate.Transaction(ctx, hash, traceId)
		if err == nil {
			logger.Debug("settled transaction found from latest poll attempt")
			return txResult, err
		}
		logger = logger.With("error", err)

		if i+1 != p.maxAttempts {
			logger.Debug("all poll attempts exhausted")
		}
		logger.Debug("got error polling for transaction, will try again")
	}
	return nil, fmt.Errorf("all polling attempts to get transaction were exhausted, last error: %w", err)
}
