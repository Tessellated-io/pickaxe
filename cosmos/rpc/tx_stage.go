package rpc

import "fmt"

const (
	TxStageUnknown TxStage = iota
	TxStageSimulation
	TxStageBroadcast
	TxStageIncluded
)

var txStageToText = map[TxStage]string{
	TxStageUnknown:    "tx_stage_unknown",
	TxStageSimulation: "tx_stage_simulation",
	TxStageBroadcast:  "tx_stage_broadcast",
	TxStageIncluded:   "tx_stage_included",
}

// fmt.Stringer

func (t TxStage) String() string {
	str, ok := txStageToText[t]
	if ok {
		return str
	}
	return fmt.Sprintf("unknown tx state: %d", t)
}

// encoding.TextMarshaler

func (t TxStage) MarshalText() ([]byte, error) {
	switch t {
	case TxStageUnknown, TxStageSimulation, TxStageBroadcast, TxStageIncluded:
		return []byte(t.String()), nil
	default:
		return nil, fmt.Errorf("cannot marshal tx stage: %s", t)
	}
}

// encoding.TextUnmarshaler

func (t *TxStage) UnmarshalText(textBytes []byte) error {
	text := string(textBytes)
	for txStage, txStageStr := range txStageToText {
		if txStageStr == text {
			*t = txStage
			return nil
		}
	}
	return fmt.Errorf("cannot unmarshal unknown tx stage: %s", text)
}
