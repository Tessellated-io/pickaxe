package rpc

import (
	"context"
	"fmt"

	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
	"google.golang.org/grpc"
)

type bankClient struct {
	delegate banktypes.QueryClient

	logger *log.Logger
}

var _ BankClient = (*bankClient)(nil)

func NewBankClient(
	conn grpc.ClientConnInterface,
	logger *log.Logger,
) BankClient {
	delegate := banktypes.NewQueryClient(conn)

	b := &bankClient{
		delegate: delegate,
		logger:   logger.With("module", "cosmos_rpc_bank_client"),
	}
	return b
}

// BankClient

func (b *bankClient) Balance(ctx context.Context, address string, denom string, traceId traceid.TraceId) (Coin, error) {
	logger := b.logger.With("address", address, "denom", denom, "trace_id", traceId)
	logger.Debug("querying address balance")

	req := &banktypes.QueryBalanceRequest{
		Address: address,
		Denom:   denom,
	}
	resp, err := b.delegate.Balance(traceid.WithGrpcTraceId(ctx, traceId), req)
	if err != nil {
		return nil, fmt.Errorf("unable to query balance of %s for %s: %w", denom, address, err)
	}

	balance := resp.Balance
	if balance == nil {
		return nil, fmt.Errorf("response was missing balance")
	}

	c := newCoin(resp.Balance.Denom, resp.Balance.Amount.BigInt())
	return c, nil
}
