package rpc

import (
	"context"
	"fmt"
	"strings"
	"sync"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"google.golang.org/grpc"
	"tailscale.com/util/singleflight"

	"github.com/tessellated-io/pickaxe/cosmos/crypto"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type authClient struct {
	delegate authtypes.QueryClient

	addressPrefix             string
	addressPrefixMu           *sync.RWMutex
	addressPrefixSingleFlight *singleflight.Group[string, string]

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

		addressPrefix:             "", // initially empty
		addressPrefixMu:           &sync.RWMutex{},
		addressPrefixSingleFlight: &singleflight.Group[string, string]{},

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
	// Fast lock to get cached address prefix, returning it if available.
	a.addressPrefixMu.RLock()
	addressPrefix := a.addressPrefix
	a.addressPrefixMu.RUnlock()

	if addressPrefix != "" {
		return addressPrefix, nil
	}

	// Function to pass to single flight:
	// - Fetch the address prefix
	// - Lock and cache the prefix
	singleFlightKey := "address_prefix"
	singleFlightFn := func(ctx context.Context) (string, error) {
		addressPrefix, err := a.fetchBech32Prefix(ctx, traceId)
		if err != nil {
			return "", err
		}

		a.addressPrefixMu.Lock()
		defer a.addressPrefixMu.Unlock()
		a.addressPrefix = addressPrefix

		return a.addressPrefix, nil
	}

	resultCh := a.addressPrefixSingleFlight.DoChanContext(ctx, singleFlightKey, singleFlightFn)
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case result := <-resultCh:
		if result.Err != nil {
			return "", result.Err
		}
		return result.Val, nil
	}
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
