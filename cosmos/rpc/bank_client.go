package rpc

import (
	"context"
	"fmt"

	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"google.golang.org/grpc"

	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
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

func (b *bankClient) Balance(ctx context.Context, address, denom string, traceId traceid.TraceId) (Coin, error) {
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

	// Validate response
	balance := resp.Balance
	if balance == nil {
		return nil, fmt.Errorf("response was missing balance")
	}
	amount := balance.Amount.BigInt()
	if amount == nil {
		return nil, fmt.Errorf("response was missing balance amount")
	}
	if amount.Sign() < 0 {
		return nil, fmt.Errorf("received negative balance: %s", amount)
	}

	if balance.Denom != denom {
		return nil, fmt.Errorf(
			"unexpected balance denomination: expected %s, got %s",
			denom,
			balance.Denom,
		)
	}

	c := newCoin(balance.Denom, amount)
	return c, nil
}
