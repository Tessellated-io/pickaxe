package rpc

import (
	"context"
	"fmt"

	"github.com/cosmos/cosmos-sdk/client/grpc/cmtservice"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
	"google.golang.org/grpc"
)

type nodeClient struct {
	delegate cmtservice.ServiceClient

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
	return n
}

// NodeClient

func (n *nodeClient) ChainId(ctx context.Context, traceId traceid.TraceId) (types.ChainId, error) {
	panic("unimplemented")
}

// Helpers

func (n *nodeClient) chainId(ctx context.Context, traceId traceid.TraceId) (types.ChainId, error) {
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
