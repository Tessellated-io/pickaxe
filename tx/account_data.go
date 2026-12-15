package tx

import (
	"context"

	"github.com/cosmos/cosmos-sdk/codec"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	coregrpc "github.com/tessellated-io/fractal/core/grpc"
)

type accountData struct {
	Address       string
	AccountNumber uint64
	Sequence      uint64
}

func getAccountData(nodeGrpcUri string, address string, cdc *codec.ProtoCodec, connectionPool *coregrpc.ConnectionPool) (*accountData, error) {
	// Connect to gRPC
	conn, err := connectionPool.Dial(nodeGrpcUri)
	if err != nil {
		return nil, err
	}
	queryClient := authtypes.NewQueryClient(conn)

	// Make a query
	query := &authtypes.QueryAccountRequest{Address: address}
	res, err := queryClient.Account(
		context.Background(),
		query,
	)
	if err != nil {
		return nil, err
	}

	// Deserialize response
	var account authtypes.AccountI
	if err := cdc.UnpackAny(res.Account, &account); err != nil {
		return nil, err
	}

	return &accountData{
		Address:       address,
		AccountNumber: account.GetAccountNumber(),
		Sequence:      account.GetSequence(),
	}, nil
}
