package rpc_test

import (
	"context"
	"testing"

	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

type prefixConn struct {
	grpc.ClientConnInterface
	requests []metadata.MD
}

func (c *prefixConn) Invoke(ctx context.Context, _ string, _, reply any, _ ...grpc.CallOption) error {
	md, _ := metadata.FromOutgoingContext(ctx)
	c.requests = append(c.requests, md)
	response := reply.(*authtypes.Bech32PrefixResponse)
	if len(c.requests) == 1 {
		response.Bech32Prefix = "invalid prefix"
	} else {
		response.Bech32Prefix = "cosmos"
	}
	return nil
}

func TestBech32PrefixCachesOnlyValidResponses(t *testing.T) {
	conn := &prefixConn{}
	client := rpc.NewAuthClient(conn, log.Default())
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-network", "cosmoshub-4")

	_, err := client.Bech32Prefix(ctx, "first")
	require.Error(t, err)

	for _, id := range []traceid.TraceId{"second", "third"} {
		prefix, err := client.Bech32Prefix(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, "cosmos", prefix)
	}

	require.Len(t, conn.requests, 2)
	assert.Equal(t, []string{"cosmoshub-4"}, conn.requests[1].Get("x-network"))
	assert.Equal(t, []string{"second"}, conn.requests[1].Get(traceid.TraceIdHeader))
}
