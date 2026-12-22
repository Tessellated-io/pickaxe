package traceid

import (
	"context"

	"google.golang.org/grpc/metadata"
)

func WithGrpcTraceId(ctx context.Context, traceId TraceId) context.Context {
	return metadata.AppendToOutgoingContext(
		ctx,
		TraceIdHeader,
		string(traceId),
	)
}
