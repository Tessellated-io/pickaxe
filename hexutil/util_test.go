package hexutil_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/hexutil"
)

func TestDecode(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []byte
	}{
		{
			name:     "no prefix",
			input:    "010203040a0b",
			expected: []byte{0x01, 0x02, 0x03, 0x04, 0x0a, 0x0b},
		},
		{
			name:     "lowercase prefix",
			input:    "0x010203040a0b",
			expected: []byte{0x01, 0x02, 0x03, 0x04, 0x0a, 0x0b},
		},
		{
			name:     "uppercase prefix",
			input:    "0X010203040A0B",
			expected: []byte{0x01, 0x02, 0x03, 0x04, 0x0a, 0x0b},
		},
		{
			name:     "mixed case",
			input:    "0xAbCd",
			expected: []byte{0xab, 0xcd},
		},
		{
			name:     "empty string",
			input:    "",
			expected: []byte{},
		},
		{
			name:     "lowercase prefix only",
			input:    "0x",
			expected: []byte{},
		},
		{
			name:     "uppercase prefix only",
			input:    "0X",
			expected: []byte{},
		},
		{
			name:     "zero byte",
			input:    "00",
			expected: []byte{0x00},
		},
		{
			name:     "leading zeros",
			input:    "0001",
			expected: []byte{0x00, 0x01},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual, err := hexutil.Decode(tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestDecodeInvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "odd length",
			input: "abc",
		},
		{
			name:  "odd length with prefix",
			input: "0xabc",
		},
		{
			name:  "invalid characters",
			input: "gg",
		},
		{
			name:  "invalid characters with prefix",
			input: "0xgg",
		},
		{
			name:  "invalid characters after valid bytes",
			input: "0xdeadbeefzz",
		},
		{
			name:  "repeated prefix",
			input: "0x0x12",
		},
		{
			name:  "embedded prefix",
			input: "12ab0x34",
		},
		{
			name:  "leading whitespace",
			input: " 0xab",
		},
		{
			name:  "trailing whitespace",
			input: "0xab ",
		},
		{
			name:  "embedded whitespace",
			input: "ab cd",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := hexutil.Decode(tt.input)
			require.Error(t, err)
		})
	}
}
