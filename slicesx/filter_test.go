package slicesx_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/slicesx"
)

func TestFilter(t *testing.T) {
	tests := []struct {
		name     string
		input    []int
		expected []int
	}{
		{"nil slice", nil, nil},
		{"empty slice", []int{}, []int{}},
		{"no matches", []int{1, 3, 5}, []int{}},
		{"all match", []int{-2, 0, 2}, []int{-2, 0, 2}},
		{"preserves order and duplicates", []int{3, 4, 1, 2, 4, 5}, []int{4, 2, 4}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := slicesx.Filter(tt.input, func(v int) bool {
				return v%2 == 0
			})

			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestFilter_CallsPredicateOncePerElement(t *testing.T) {
	input := []int{3, 1, 2, 1}
	var visited []int

	slicesx.Filter(input, func(v int) bool {
		visited = append(visited, v)
		return v > 1
	})

	assert.Equal(t, input, visited)
}

func TestFilter_DoesNotMutateInput(t *testing.T) {
	input := []int{1, 2, 3}
	result := slicesx.Filter(input, func(v int) bool {
		return v > 1
	})

	require.Equal(t, []int{2, 3}, result)
	assert.Equal(t, []int{1, 2, 3}, input)

	result[0] = 100
	assert.Equal(t, []int{1, 2, 3}, input)
}

func TestFilter_PreservesSliceType(t *testing.T) {
	type names []string
	input := names{"Alice", "Bob"}

	result := slicesx.Filter(input, func(name string) bool {
		return name != ""
	})

	require.Equal(t, names{"Alice", "Bob"}, result)

	// Even when every element matches, the result has its own backing array.
	result[0] = "Carol"
	assert.Equal(t, names{"Alice", "Bob"}, input)
}
