package rpc

import (
	"fmt"
	"math/big"
)

// Account is an account on a blockchain
type Account interface {
	fmt.Stringer

	// Address is the Bech32 encoded address of the account, with a prefix
	Address() string

	// AccountNumber is the account number of the account
	AccountNumber() uint64

	// Sequence is the sequence number of the account
	Sequence() uint64
}

// Coin represents an integer amount of a denomination.
type Coin interface {
	fmt.Stringer

	// The denom of the coin
	Denom() string

	// Amount returns the amount in the denomination's base units.
	// The caller may freely mutate the returned value.
	Amount() *big.Int
}

// TxStage is the stage of a transaction
type TxStage uint8

// TxResult contains the result of operating on a transaction at a specific stage
type TxResult interface {
	fmt.Stringer

	// Stage is the stage of the result
	Stage() TxStage

	// Hash is the hex encoded transaction hash
	Hash() string

	// Code is the return code from the broadcast
	Code() uint32

	// Codespace is the codespace that the code belongs to
	Codespace() string

	// RawLog is the raw log returned from the broadcast
	RawLog() string

	// GasWanted returns the requested gas limit and whether it is available.
	GasWanted() (int64, bool)
}

// TxClient is a client for working with transactions
type TxClient interface {
}
