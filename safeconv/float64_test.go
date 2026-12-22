package safeconv_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/safeconv"
)

func TestFloat64ToUint64(t *testing.T) {
	testCases := []struct {
		name     string
		input    float64
		expected uint64
	}{
		{
			name:     "zero",
			input:    0,
			expected: 0,
		},
		{
			name:     "negative zero",
			input:    math.Copysign(0, -1),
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
			name:     "fractional value truncates",
			input:    123.456,
			expected: 123,
		},
		{
			name:     "fractional value does not round up",
			input:    1.999999,
			expected: 1,
		},
		{
			name:     "fractional value less than one",
			input:    0.999999,
			expected: 0,
		},
		{
			name:     "smallest positive float64",
			input:    math.SmallestNonzeroFloat64,
			expected: 0,
		},
		{
			name:     "max uint32",
			input:    math.MaxUint32,
			expected: math.MaxUint32,
		},
		{
			name:     "greater than max int64",
			input:    1 << 63,
			expected: 1 << 63,
		},
		{
			name:     "largest representable float64 below uint64 overflow",
			input:    math.Nextafter(1<<64, 0),
			expected: 1<<64 - 2048,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := safeconv.Float64ToUint64(testCase.input)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, result)
		})
	}
}

func TestFloat64ToUint64_Overflow(t *testing.T) {
	testCases := []float64{
		1 << 64,
		float64(math.MaxUint64),
		math.Nextafter(1<<64, math.Inf(1)),
		math.MaxFloat64,
	}

	for _, input := range testCases {
		result, err := safeconv.Float64ToUint64(input)

		assert.ErrorIs(t, err, safeconv.ErrOverflow)
		assert.Zero(t, result)
	}
}

func TestFloat64ToUint64_Negative(t *testing.T) {
	testCases := []float64{
		-1,
		-0.1,
		-123.456,
		-math.SmallestNonzeroFloat64,
		-math.MaxFloat64,
	}

	for _, input := range testCases {
		result, err := safeconv.Float64ToUint64(input)

		assert.ErrorIs(t, err, safeconv.ErrNegative)
		assert.Zero(t, result)
	}
}

func TestFloat64ToUint64_NonFinite(t *testing.T) {
	testCases := []float64{
		math.NaN(),
		math.Inf(1),
		math.Inf(-1),
	}

	for _, input := range testCases {
		result, err := safeconv.Float64ToUint64(input)

		assert.ErrorIs(t, err, safeconv.ErrNonFinite)
		assert.Zero(t, result)
	}
}
