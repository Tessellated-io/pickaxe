package hexutil

import (
	"encoding/hex"
	"strings"
)

// Decode decodes a hexadecimal string with an optional 0x or 0X prefix.
// If the input is malformed, Decode returns the bytes decoded before
// the error, along with the error.
func Decode(in string) ([]byte, error) {
	if strings.HasPrefix(in, "0x") || strings.HasPrefix(in, "0X") {
		in = in[2:]
	}

	return hex.DecodeString(in)
}
