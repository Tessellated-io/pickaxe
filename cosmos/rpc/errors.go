package rpc

import "errors"

var ErrTransactionNotFound = errors.New("transaction not found, it may not be included in the blockchain yet")
