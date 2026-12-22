package rpc

import "fmt"

const (
	TxStageUnknown TxStage = iota
	TxStageBroadcast
	TxStageIncluded
)

var txStageToText = map[TxStage]string{
	TxStageUnknown:   "tx_stage_unknown",
	TxStageBroadcast: "tx_stage_broadcast",
	TxStageIncluded:  "tx_stage_included",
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
	text, ok := txStageToText[t]
	if !ok {
		return nil, fmt.Errorf("cannot marshal tx stage: %d", t)
	}
	return []byte(text), nil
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
