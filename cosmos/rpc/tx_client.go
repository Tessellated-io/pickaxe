package rpc

import (
	"context"
	"errors"
	"fmt"

	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/safeconv"
	"github.com/tessellated-io/pickaxe/traceid"
)

type txClient struct {
	delegate txtypes.ServiceClient

	logger *log.Logger
}

var _ TxClient = (*txClient)(nil)

func NewTxClient(
	conn grpc.ClientConnInterface,
	logger *log.Logger,
) TxClient {
	delegate := txtypes.NewServiceClient(conn)

	t := &txClient{
		delegate: delegate,
		logger:   logger.With("module", "cosmos_rpc_tx_client"),
	}
	return t
}

// TxClient

func (t *txClient) Broadcast(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (TxResult, error) {
	logger := t.logger.With("trace_id", traceId)
	logger.Debug("broadcasting transaction")

	// Make rpc request
	req := &txtypes.BroadcastTxRequest{
		TxBytes: txBytes,
		Mode:    txtypes.BroadcastMode_BROADCAST_MODE_SYNC,
	}
	resp, err := t.delegate.BroadcastTx(traceid.WithGrpcTraceId(ctx, traceId), req)
	if err != nil {
		return nil, fmt.Errorf("unable to broadcast tx: %w", err)
	}

	txResponse := resp.TxResponse
	if txResponse == nil {
		return nil, errors.New("broadcast response was missing a tx response")
	}

	txResult := newBroadcastTxResult(txResponse.TxHash, txResponse.Code, txResponse.Codespace, txResponse.RawLog)
	return txResult, nil
}

func (t *txClient) Simulate(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (SimulationResult, error) {
	logger := t.logger.With("trace_id", traceId)
	logger.Debug("simulating transaction")

	// Make rpc request
	req := &txtypes.SimulateRequest{
		TxBytes: txBytes,
	}
	resp, err := t.delegate.Simulate(traceid.WithGrpcTraceId(ctx, traceId), req)
	if err != nil {
		return nil, fmt.Errorf("unable to simulate tx: %w", err)
	}

	// Bundle response to a TxResult
	gasInfo := resp.GetGasInfo()
	if gasInfo == nil {
		return nil, errors.New("simulation response was missing gas info")
	}
	gasUsed := gasInfo.GasUsed

	result := newSimulationResult(gasUsed)
	return result, nil
}

func (t *txClient) Transaction(ctx context.Context, hash string, traceId traceid.TraceId) (TxResult, error) {
	logger := t.logger.With("hash", hash, "trace_id", traceId)
	logger.Debug("getting transaction")

	// Make rpc request
	req := &txtypes.GetTxRequest{
		Hash: hash,
	}
	resp, err := t.delegate.GetTx(traceid.WithGrpcTraceId(ctx, traceId), req)
	if err != nil {
		// Return a sentinel for not found
		grpcErr, ok := status.FromError(err)
		if ok && grpcErr.Code() == codes.NotFound {
			return nil, ErrTransactionNotFound
		}

		return nil, fmt.Errorf("unable to get tx %s: %w", hash, err)
	}

	txResponse := resp.TxResponse
	if txResponse == nil {
		return nil, fmt.Errorf("tx request for %s was missing a tx response", hash)
	}

	gasWanted, err := safeconv.Int64ToUint64(txResponse.GasWanted)
	if err != nil {
		return nil, fmt.Errorf("unable to convert gas wanted for tx %s: %w", hash, err)
	}

	txResult := newIncludedTxResult(txResponse.TxHash, txResponse.Code, txResponse.Codespace, txResponse.RawLog, gasWanted)

	return txResult, nil
}
