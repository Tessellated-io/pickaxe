package safeconv

import "errors"

var (
	ErrOverflow = errors.New("value overflows target type")
	ErrNegative = errors.New("negative value cannot be represented as an unsigned integer")
)
