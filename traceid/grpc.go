package traceid

import (
	"context"

	"google.golang.org/grpc/metadata"
)

func AddToGrpcContext(ctx context.Context, traceId TraceId) context.Context {
	md := metadata.New(make(map[string]string))
	md.Set(TraceIdHeader, string(traceId))
	return metadata.NewOutgoingContext(ctx, md)
}
