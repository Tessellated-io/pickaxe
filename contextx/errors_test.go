package contextx_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	contextx "github.com/tessellated-io/pickaxe/contextx"
)

func TestIsContextError(t *testing.T) {
	type testCase struct {
		name     string
		err      error
		expected bool
	}

	testCases := []*testCase{
		{
			name:     "deadline exceeded",
			err:      context.DeadlineExceeded,
			expected: true,
		},
		{
			name:     "canceled",
			err:      context.Canceled,
			expected: true,
		},
		{
			name:     "wrapped deadline exceeded",
			err:      fmt.Errorf("wrapped: %w", context.DeadlineExceeded),
			expected: true,
		},
		{
			name:     "canceled",
			err:      fmt.Errorf("wrapped: %w", context.Canceled),
			expected: true,
		},
		{
			name:     "non context error",
			err:      errors.New("this error is not from a context"),
			expected: false,
		},
	}

	for _, testCase := range testCases {
		result := contextx.IsContextError(testCase.err)
		assert.Equal(t, testCase.expected, result, fmt.Sprintf("%s: unexpected result", testCase.name))
	}
}
