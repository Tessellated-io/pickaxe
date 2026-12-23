package gas

import "fmt"

const (
	FeedbackUnknwon Feedback = iota
	FeedbackSuccess
	FeedbackPriceTooLow
	FeedbackGasLimitTooLow
)

var feedbackToText = map[Feedback]string{
	FeedbackUnknwon:        "feedback_unknown",
	FeedbackSuccess:        "feedback_success",
	FeedbackPriceTooLow:    "feedback_price_too_low",
	FeedbackGasLimitTooLow: "feedback_gas_limit_too_low",
}

// fmt.Stringer

func (f Feedback) String() string {
	str, ok := feedbackToText[f]
	if ok {
		return str
	}
	return fmt.Sprintf("unknown feedback value: %d", f)
}

// encoding.TextMarshaler

func (f Feedback) MarshalText() ([]byte, error) {
	text, ok := feedbackToText[f]
	if !ok {
		return nil, fmt.Errorf("cannot marshal feedback: %d", f)
	}
	return []byte(text), nil
}

// encoding.TextUnmarshaler

func (f *Feedback) UnmarshalText(textBytes []byte) error {
	text := string(textBytes)
	for feedback, feedbackStr := range feedbackToText {
		if feedbackStr == text {
			*f = feedback
			return nil
		}
	}
	return fmt.Errorf("cannot unmarshal unknown feedback value: %s", text)
}
