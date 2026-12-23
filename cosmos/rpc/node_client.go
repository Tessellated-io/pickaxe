package rpc

import (
	"context"
	"errors"
	"fmt"

	"github.com/cosmos/cosmos-sdk/client/grpc/cmtservice"
	"google.golang.org/grpc"

	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/safeconv"
	"github.com/tessellated-io/pickaxe/syncx"
	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
)

type nodeClient struct {
	delegate cmtservice.ServiceClient

	// Lazily initialized values
	chainId syncx.LazyValue[types.ChainId]

	logger *log.Logger
}

var _ NodeClient = (*nodeClient)(nil)

func NewNodeClient(
	conn grpc.ClientConnInterface,
	logger *log.Logger,
) NodeClient {
	delegate := cmtservice.NewServiceClient(conn)

	n := &nodeClient{
		delegate: delegate,
		logger:   logger.With("module", "cosmos_rpc_node_client"),
	}

	// Setup lazy fetchers
	n.chainId = syncx.NewLazyValue(n.fetchChainId)

	return n
}

// NodeClient

func (n *nodeClient) ChainId(ctx context.Context, traceId traceid.TraceId) (types.ChainId, error) {
	return n.chainId.Get(ctx, traceId)
}

func (n *nodeClient) LatestBlockHeight(ctx context.Context, traceId traceid.TraceId) (uint64, error) {
	logger := n.logger.With("trace_id", traceId)
	logger.Debug("fetching block height")

	resp, err := n.delegate.GetLatestBlock(
		traceid.WithGrpcTraceId(ctx, traceId),
		&cmtservice.GetLatestBlockRequest{},
	)
	if err != nil {
		return 0, fmt.Errorf("unable to get latest block: %w", err)
	}

	// SDK v0.47+
	if block := resp.GetSdkBlock(); block != nil {
		return safeconv.Int64ToUint64(block.Header.Height)
	}

	// Legacy Cosmos SDK
	if block := resp.GetBlock(); block != nil {
		return safeconv.Int64ToUint64(block.Header.Height)
	}

	return 0, errors.New("latest block response contained no block")
}

// Helpers

func (n *nodeClient) fetchChainId(ctx context.Context, traceId traceid.TraceId) (types.ChainId, error) {
	logger := n.logger.With("trace_id", traceId)
	logger.Debug("fetching chain id")

	resp, err := n.delegate.GetNodeInfo(
		traceid.WithGrpcTraceId(ctx, traceId),
		&cmtservice.GetNodeInfoRequest{},
	)
	if err != nil {
		return nil, fmt.Errorf("unable to get node info: %w", err)
	}

	return types.NewChainId(resp.GetDefaultNodeInfo().GetNetwork())
}
