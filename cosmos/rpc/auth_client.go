package rpc

import (
	"context"
	"fmt"
	"strings"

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

func NewAuthClient(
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
	logger := a.logger.With("address", address, "trace_id", traceId)
	logger.Debug("retrieving account")

	req := &authtypes.QueryAccountInfoRequest{
		Address: address,
	}
	resp, err := a.delegate.AccountInfo(traceid.WithGrpcTraceId(ctx, traceId), req)
	if err != nil {
		return nil, fmt.Errorf("unable to get account for address %s: %w", address, err)
	}

	info := resp.GetInfo()
	if info == nil {
		return nil, fmt.Errorf("missing account info for address %s", address)
	}

	// Defensive validation
	if !strings.EqualFold(info.Address, address) {
		return nil, fmt.Errorf(
			"unexpected account address: expected %s, got %s",
			address,
			info.Address,
		)
	}

	return newAccount(
		info.Address,
		info.AccountNumber,
		info.Sequence,
	), nil
}
