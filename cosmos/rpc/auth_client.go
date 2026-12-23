package rpc

import (
	"context"
	"fmt"
	"strings"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/tessellated-io/pickaxe/cosmos/crypto"
	"github.com/tessellated-io/pickaxe/lazy"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type authClient struct {
	delegate authtypes.QueryClient

	addressPrefix *lazy.Value[string]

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

		addressPrefix: lazy.NewValue[string](),

		logger: logger.With("module", "cosmos_rpc_auth_client"),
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

func (a *authClient) Bech32Prefix(ctx context.Context, traceId traceid.TraceId) (string, error) {
	return a.addressPrefix.Get(ctx, func(fetchCtx context.Context) (string, error) {
		// Keep the initiating caller's outgoing metadata on the shared RPC.
		if md, ok := metadata.FromOutgoingContext(ctx); ok {
			fetchCtx = metadata.NewOutgoingContext(fetchCtx, md)
		}
		return a.fetchBech32Prefix(fetchCtx, traceId)
	})
}

// Helpers

func (a *authClient) fetchBech32Prefix(ctx context.Context, traceId traceid.TraceId) (string, error) {
	logger := a.logger.With("trace_id", traceId)
	logger.Debug("retrieving bech32 prefix")

	req := &authtypes.Bech32PrefixRequest{}
	resp, err := a.delegate.Bech32Prefix(traceid.WithGrpcTraceId(ctx, traceId), req)
	if err != nil {
		return "", fmt.Errorf("unable to get bech32 prefix: %w", err)
	}

	prefix := resp.GetBech32Prefix()
	if err := crypto.ValidateAddressPrefix(prefix); err != nil {
		return "", fmt.Errorf("invalid bech32 prefix returned by chain: %w", err)
	}

	return prefix, nil
}
