package safeconv

import "errors"

var (
	ErrOverflow  = errors.New("value overflows target type")
	ErrNegative  = errors.New("negative value cannot be represented as target type")
	ErrNonFinite = errors.New("non finite value cannot be represented as target type")
)
