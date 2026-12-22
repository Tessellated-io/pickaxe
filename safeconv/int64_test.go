package safeconv_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/safeconv"
)

func TestInt64ToUint64(t *testing.T) {
	testCases := []struct {
		name     string
		input    int64
		expected uint64
	}{
		{
			name:     "zero",
			input:    0,
			expected: 0,
		},
		{
			name:     "one",
			input:    1,
			expected: 1,
		},
		{
			name:     "positive integer",
			input:    123456,
			expected: 123456,
		},
		{
			name:     "max int32",
			input:    math.MaxInt32,
			expected: math.MaxInt32,
		},
		{
			name:     "max uint32",
			input:    math.MaxUint32,
			expected: math.MaxUint32,
		},
		{
			name:     "greater than max uint32",
			input:    math.MaxUint32 + 1,
			expected: math.MaxUint32 + 1,
		},
		{
			name:     "max int64",
			input:    math.MaxInt64,
			expected: math.MaxInt64,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := safeconv.Int64ToUint64(testCase.input)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, result)
		})
	}
}

func TestInt64ToUint64_Negative(t *testing.T) {
	testCases := []int64{
		-1,
		-123456,
		math.MinInt32,
		math.MinInt32 - 1,
		math.MinInt64,
	}

	for _, input := range testCases {
		result, err := safeconv.Int64ToUint64(input)

		assert.ErrorIs(t, err, safeconv.ErrNegative)
		assert.Zero(t, result)
	}
}
