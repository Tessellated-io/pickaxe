package rpc

import (
	"context"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"google.golang.org/grpc"

	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type authClient struct {
	delegate authtypes.QueryClient

	logger *log.Logger
}

var _ AuthClient = (*authClient)(nil)

func NewTxClient(
	conn grpc.ClientConnInterface,
	logger *log.Logger,
) AuthClient {
	delegate := authtypes.NewQueryClient(conn)

	t := &authClient{
		delegate: delegate,
		logger:   logger.With("module", "cosmos_rpc_auth_client"),
	}
	return t
}

// AuthClient

func (a *authClient) Account(ctx context.Context, address string, traceId traceid.TraceId) (Account, error) {
	logger := a.logger.With("trace_id", traceId)
	logger.Debug("retrieving account")

}
