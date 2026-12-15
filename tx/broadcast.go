package tx

import (
	"context"

	txtypes "github.com/cosmos/cosmos-sdk/types/tx"

	coregrpc "github.com/tessellated-io/fractal/core/grpc"
)

func broadcastTx(
	txBytes []byte,
	broadcastMode txtypes.BroadcastMode,
	nodeGrpcUri string,
	connectionPool *coregrpc.ConnectionPool,
) (*txtypes.BroadcastTxResponse, error) {
	// Connect to gRPC
	conn, err := connectionPool.Dial(nodeGrpcUri)
	if err != nil {
		return nil, err
	}
	queryClient := txtypes.NewServiceClient(conn)

	// Form a query
	query := &txtypes.BroadcastTxRequest{
		Mode:    broadcastMode,
		TxBytes: txBytes,
	}
	return queryClient.BroadcastTx(
		context.Background(),
		query,
	)
}
