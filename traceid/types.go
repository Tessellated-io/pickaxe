package traceid

// TraceId header is the header used on http and grpc requests
const TraceIdHeader = "x-trace-id"

// TraceId is an opaque identifier used to trace requests in logging and network rpcs across services
type TraceId string
