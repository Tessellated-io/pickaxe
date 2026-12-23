package types_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/types"
)

func TestNewChainId(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "unchanged",
			input:    "cosmoshub-4",
			expected: "cosmoshub-4",
		},
		{
			name:     "trims whitespace",
			input:    "  CosmosHub-4\t\n",
			expected: "CosmosHub-4",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			chainId, err := types.NewChainId(testCase.input)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, chainId.String())
		})
	}
}

func TestNewChainId_Empty(t *testing.T) {
	testCases := []string{"", "   ", "\t\n"}

	for _, input := range testCases {
		chainId, err := types.NewChainId(input)

		assert.ErrorIs(t, err, types.ErrEmptyChainId)
		assert.Nil(t, chainId)
	}
}

func TestChainId_IsEqual(t *testing.T) {
	chainId, err := types.NewChainId("cosmoshub-4")
	require.NoError(t, err)

	equalChainId, err := types.NewChainId("  cosmoshub-4  ")
	require.NoError(t, err)

	differentChainId, err := types.NewChainId("osmosis-1")
	require.NoError(t, err)

	assert.True(t, chainId.IsEqual(equalChainId))
	assert.False(t, chainId.IsEqual(differentChainId))

	assert.False(t, chainId.IsEqual(nil))

	differentCase, err := types.NewChainId("CosmosHub-4")
	require.NoError(t, err)
	assert.False(t, chainId.IsEqual(differentCase))
}

func TestChainId_Clone(t *testing.T) {
	chainId, err := types.NewChainId("cosmoshub-4")
	require.NoError(t, err)

	clone := chainId.Clone()

	assert.True(t, chainId.IsEqual(clone))
	assert.Equal(t, chainId, clone)
}
