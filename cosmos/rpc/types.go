package rpc

import (
	"context"
	"fmt"
	"math/big"

	"github.com/tessellated-io/pickaxe/traceid"
	"github.com/tessellated-io/pickaxe/types"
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

// SimulationResult is the result of simulating a transaction
type SimulationResult interface {
	fmt.Stringer

	// GasUsed is how much gas the transaction used during simulation
	GasUsed() uint64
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
	GasWanted() (uint64, bool)

	// IsSuccessful returns whether the transaction succeeded at its current stage. A successful broadcast does not guarantee successful
	// inclusion or execution.
	IsSuccessful() bool
}

// AuthClient provides access to the cosmos-sdk auth module.
type AuthClient interface {
	// Account gets account details for an address
	Account(ctx context.Context, address string, traceId traceid.TraceId) (Account, error)

	// Bech32Prefix retrieves the account address prefix used by the chain. The address prefix is cached after the first successful fetch.
	Bech32Prefix(ctx context.Context, traceId traceid.TraceId) (string, error)
}

// Bank client is a client for working with the cosmos-sdk bank module
type BankClient interface {
	// Balance returns the balance of the given denomination for the specified account.
	Balance(ctx context.Context, address, denom string, traceId traceid.TraceId) (Coin, error)
}

// TxClient is a client for working with transactions
type TxClient interface {
	// Broadcast submits the given transaction bytes and waits for CheckTx. Callers must inspect TxResult.Code() to determine whether the
	// transaction was accepted. Acceptance does not guarantee inclusion.
	Broadcast(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (TxResult, error)

	// Simulate simulates the given transaction bytes and returns its gas consumption.
	Simulate(ctx context.Context, txBytes []byte, traceId traceid.TraceId) (SimulationResult, error)

	// Transaction retrieves a transaction from the chain
	Transaction(ctx context.Context, hash string, traceId traceid.TraceId) (TxResult, error)
}

// NodeClient is a client for getting information about a node
type NodeClient interface {
	// ChainId gets the chain id from the node. The chain id is cached after the first successful fetch
	ChainId(ctx context.Context, traceId traceid.TraceId) (types.ChainId, error)

	// LatestBlockHeight gets the latest block height from the chain
	LatestBlockHeight(ctx context.Context, traceId traceid.TraceId) (uint64, error)
}
