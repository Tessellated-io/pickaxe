package rpc

import (
	"context"
	"errors"
	"fmt"

	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/tessellated-io/pickaxe/log"
	"google.golang.org/grpc"
)

type txClient struct {
	delegate txtypes.ServiceClient

	logger *log.Logger
}

var _ TxClient = (*txClient)(nil)

func newTxClient(
	conn *grpc.ClientConn,
	logger *log.Logger,
) TxClient {
	delegate := txtypes.NewServiceClient(conn)

	t := &txClient{
		delegate: delegate,
		logger:   logger.With("cosmos_rpc_tx_client"),
	}
	return t
}

// TxClient

func (t *txClient) Simulate(ctx context.Context, txBytes []byte) error {
	logger := t.logger.With()
	logger.Debug("simulating transaction")

	// Make rpc request
	req := &txtypes.SimulateRequest{
		TxBytes: txBytes,
	}
	resp, err := t.delegate.Simulate(ctx, req)
	if err != nil {
		return fmt.Errorf("unable to simulate tx: %w", err)
	}

	// Bundle response to a TxResult
	gasInfo := resp.GetGasInfo()
	if gasInfo == nil {
		return errors.New("simulation response was missing gas info")
	}
	simResult := resp.GetResult()
	if simResult == nil {
		return errors.New("simulation response was missing a result")
	}

	txResult := newSimulationTxResult(
		hash,
		code,
		codespace,
		rawLog,
		&gasInfo.GasWanted,
	)

}
