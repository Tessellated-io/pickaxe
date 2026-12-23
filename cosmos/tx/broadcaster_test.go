package tx

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/tessellated-io/pickaxe/cosmos/rpc"
	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/traceid"
)

func TestIsRetryable(t *testing.T) {
	rejected := func(code uint32) retryResult {
		return retryResult{stage: rpc.TxStageBroadcast, space: sdkerrors.RootCodespace, code: code}
	}
	full := rejected(sdkerrors.ErrMempoolIsFull.ABCICode())
	failure := errors.New("transaction failed")
	for _, tc := range []struct {
		name   string
		result rpc.TxResult
		err    error
		want   bool
	}{
		{"mempool full", full, failure, true},
		{"timeout height rejected", rejected(sdkerrors.ErrTxTimeoutHeight.ABCICode()), failure, true},
		{"different codespace", retryResult{stage: rpc.TxStageBroadcast, space: "other", code: full.code}, failure, false},
		{"already included", retryResult{stage: rpc.TxStageIncluded, space: full.space, code: full.code}, failure, false},
		{"already in mempool", rejected(sdkerrors.ErrTxInMempoolCache.ABCICode()), failure, false},
		{"insufficient fee", rejected(sdkerrors.ErrInsufficientFee.ABCICode()), failure, false},
		{"out of gas", rejected(sdkerrors.ErrOutOfGas.ABCICode()), failure, false},
		{"wrong sequence", rejected(sdkerrors.ErrWrongSequence.ABCICode()), failure, false},
		{"unknown failure", nil, failure, false},
		{"no error", full, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, isRetryable(tc.result, tc.err))
		})
	}
}

func TestSignAndBroadcastRetries(t *testing.T) {
	unavailable := status.Error(codes.Unavailable, "node unavailable")
	deadline := status.Error(codes.DeadlineExceeded, "RPC deadline")
	invalid := status.Error(codes.InvalidArgument, "invalid message")
	for _, tc := range []struct {
		name           string
		heightErr      error
		buildErr       error
		broadcastErr   error
		lookupErr      error
		wantBuilds     int
		wantBroadcasts int
		wantErr        error
	}{
		{name: "success", wantBuilds: 1, wantBroadcasts: 1},
		{name: "height unavailable", heightErr: unavailable, wantBuilds: 1, wantBroadcasts: 1},
		{name: "account unavailable", buildErr: fmt.Errorf("account: %w", unavailable), wantBuilds: 2, wantBroadcasts: 1},
		{name: "simulation deadline", buildErr: deadline, wantBuilds: 2, wantBroadcasts: 1},
		{name: "invalid message", buildErr: invalid, wantBuilds: 1, wantErr: invalid},
		{name: "lost response", broadcastErr: unavailable, wantBuilds: 1, wantBroadcasts: 1, wantErr: unavailable},
		{name: "broadcast deadline", broadcastErr: deadline, wantBuilds: 1, wantBroadcasts: 1, wantErr: deadline},
		{name: "unknown inclusion", lookupErr: unavailable, wantBuilds: 1, wantBroadcasts: 1, wantErr: unavailable},
		{name: "expired", lookupErr: rpc.ErrTransactionNotFound, wantBuilds: 1, wantBroadcasts: 1, wantErr: ErrTransactionTimedOut},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := &retryNode{firstErr: tc.heightErr}
			builder := &retryBuilder{firstErr: tc.buildErr}
			client := &retryClient{broadcastErr: tc.broadcastErr, lookupErr: tc.lookupErr}
			b, err := NewBroadcaster(builder, node, client, 2, time.Millisecond, time.Millisecond, 1, log.NewLogger("error"))
			require.NoError(t, err)

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			hash, err := b.SignAndBroadcast(ctx, nil, "", "test")
			require.ErrorIs(t, err, tc.wantErr)
			if tc.wantErr == nil {
				require.Equal(t, "hash", hash)
			} else {
				require.Empty(t, hash)
			}
			require.Equal(t, tc.wantBuilds, builder.calls)
			require.Equal(t, tc.wantBroadcasts, client.calls)
		})
	}
}

func TestSignAndBroadcastStopsAtAttemptLimit(t *testing.T) {
	builder := &retryBuilder{}
	client := &retryClient{rejectCode: sdkerrors.ErrMempoolIsFull.ABCICode()}
	b, err := NewBroadcaster(builder, &retryNode{}, client, 3, time.Millisecond, time.Millisecond, 1, log.NewLogger("error"))
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	hash, err := b.SignAndBroadcast(ctx, nil, "", "test")
	require.ErrorContains(t, err, "after 3 attempts")
	require.Empty(t, hash)
	require.Equal(t, 3, builder.calls)
	require.Equal(t, 3, client.calls)
}

type retryNode struct {
	rpc.NodeClient
	firstErr error
	height   uint64
}

func (n *retryNode) LatestBlockHeight(context.Context, traceid.TraceId) (uint64, error) {
	// Advance past the one-block timeout by the first inclusion poll.
	n.height += 2
	if n.height == 2 && n.firstErr != nil {
		return 0, n.firstErr
	}
	return n.height, nil
}

type retryBuilder struct {
	firstErr error
	calls    int
}

func (b *retryBuilder) BuildSignedTransaction(context.Context, []types.Msg, string, uint64, traceid.TraceId) ([]byte, error) {
	b.calls++
	if b.calls == 1 && b.firstErr != nil {
		return nil, b.firstErr
	}
	return []byte("signed"), nil
}

type retryClient struct {
	rpc.TxClient
	rejectCode   uint32
	broadcastErr error
	lookupErr    error
	calls        int
}

func (c *retryClient) Broadcast(context.Context, []byte, traceid.TraceId) (rpc.TxResult, error) {
	c.calls++
	if c.broadcastErr != nil {
		return nil, c.broadcastErr
	}
	return retryResult{stage: rpc.TxStageBroadcast, space: sdkerrors.RootCodespace, code: c.rejectCode}, nil
}

func (c *retryClient) Transaction(context.Context, string, traceid.TraceId) (rpc.TxResult, error) {
	if c.lookupErr != nil {
		return nil, c.lookupErr
	}
	return retryResult{stage: rpc.TxStageIncluded}, nil
}

type retryResult struct {
	stage rpc.TxStage
	space string
	code  uint32
}

func (r retryResult) Stage() rpc.TxStage      { return r.stage }
func (r retryResult) Code() uint32            { return r.code }
func (r retryResult) Codespace() string       { return r.space }
func (r retryResult) IsSuccessful() bool      { return r.code == 0 }
func (retryResult) Hash() string              { return "hash" }
func (retryResult) String() string            { return "test result" }
func (retryResult) RawLog() string            { return "" }
func (retryResult) GasWanted() (uint64, bool) { return 0, false }
