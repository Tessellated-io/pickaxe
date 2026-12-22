package traceid

import "uuid"

// NewTraceId creates a new trace id
func NewTraceId() TraceId {
	return TraceId(uuid.New().String())
}

// IsEqual checks for equality
func (t TraceId) IsEqual(other TraceId) bool {
	return t == other
}
