package rpc

import "fmt"

type txResult struct {
	stage TxStage

	hash      string
	code      uint32
	codespace string
	rawLog    string
	gasWanted *int64
}

var _ TxResult = (*txResult)(nil)

func newSimulationTxResult(
	hash string,
	code uint32,
	codespace string,
	rawLog string,
	gasWanted *int64,
) *txResult {
	stage := TxStageSimulation

	t := &txResult{
		stage:     stage,
		hash:      hash,
		code:      code,
		codespace: codespace,
		rawLog:    rawLog,
		gasWanted: gasWanted,
	}
	return t
}

func newBroadcastTxResult(
	hash string,
	code uint32,
	codespace string,
	rawLog string,
	gasWanted *int64,
) *txResult {
	stage := TxStageBroadcast

	t := &txResult{
		stage:     stage,
		hash:      hash,
		code:      code,
		codespace: codespace,
		rawLog:    rawLog,
		gasWanted: gasWanted,
	}
	return t
}

func newIncludedTxResult(
	hash string,
	code uint32,
	codespace string,
	rawLog string,
	gasWanted *int64,
) *txResult {
	stage := TxStageIncluded

	t := &txResult{
		stage:     stage,
		hash:      hash,
		code:      code,
		codespace: codespace,
		rawLog:    rawLog,
		gasWanted: gasWanted,
	}
	return t
}

// TxResult

func (t *txResult) Code() uint32 {
	return t.code
}

func (t *txResult) Codespace() string {
	return t.codespace
}

func (t *txResult) GasWanted() (int64, bool) {
	// Broadcasts can be async not contain gas
	if t.gasWanted == nil {
		return 0, false
	}
	return *t.gasWanted, true
}

func (t *txResult) Hash() string {
	return t.hash
}

func (t *txResult) RawLog() string {
	return t.rawLog
}

func (t *txResult) Stage() TxStage {
	return t.stage
}

// fmt.Stringer

func (t *txResult) String() string {
	return fmt.Sprintf("%s<stage=%s, code=%d, codespace=%s, raw_log=%s>", t.hash, t.stage, t.code, t.codespace, t.rawLog)
}
