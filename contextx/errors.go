package contextx

import (
	"context"
	"errors"
)

func IsContextError(err error) bool {
	// Short circuit if there is no error
	if err == nil {
		return false
	}

	// Check for context errors
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	return false
}
