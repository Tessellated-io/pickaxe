package slicesx_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tessellated-io/pickaxe/slicesx"
)

func TestMap(t *testing.T) {
	tests := []struct {
		name     string
		input    []int
		expected []string
	}{
		{
			name:     "nil slice",
			input:    nil,
			expected: nil,
		},
		{
			name:     "empty slice",
			input:    []int{},
			expected: []string{},
		},
		{
			name:     "single element",
			input:    []int{42},
			expected: []string{"42"},
		},
		{
			name:     "multiple elements",
			input:    []int{1, 2, 3},
			expected: []string{"1", "2", "3"},
		},
		{
			name:     "preserves order and duplicates",
			input:    []int{3, 1, 2, 1, 3},
			expected: []string{"3", "1", "2", "1", "3"},
		},
		{
			name:     "zero and negative values",
			input:    []int{-1, 0, 1},
			expected: []string{"-1", "0", "1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := slicesx.Map(tt.input, strconv.Itoa)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMap_DoesNotMutateInput(t *testing.T) {
	input := []int{1, 2, 3}

	result := slicesx.Map(input, func(v int) int {
		return v * 2
	})

	assert.Equal(t, []int{2, 4, 6}, result)
	assert.Equal(t, []int{1, 2, 3}, input)

	// Ensure the result has its own backing array.
	result[0] = 100
	assert.Equal(t, []int{1, 2, 3}, input)
}

func TestMap_CallsFunctionOncePerElement(t *testing.T) {
	input := []int{3, 1, 2, 1}
	var visited []int

	slicesx.Map(input, func(v int) int {
		visited = append(visited, v)
		return v
	})

	assert.Equal(t, input, visited)
}

func TestMap_StructToPrimitive(t *testing.T) {
	type user struct {
		Name string
	}

	input := []user{
		{Name: "Alice"},
		{Name: "Bob"},
	}

	result := slicesx.Map(input, func(u user) string {
		return u.Name
	})

	assert.Equal(t, []string{"Alice", "Bob"}, result)
}
