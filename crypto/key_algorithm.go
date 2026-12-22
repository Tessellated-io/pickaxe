package crypto

import "fmt"

const (
	KeyAlgorithmUnknown KeyAlgorithm = iota
	KeyAlgorithmSecp256k1
)

var keyAlgorithmToText = map[KeyAlgorithm]string{
	KeyAlgorithmUnknown:   "key_algorithm_unknown",
	KeyAlgorithmSecp256k1: "key_algorithm_secp256k1",
}

// fmt.Stringer

func (k KeyAlgorithm) String() string {
	str, ok := keyAlgorithmToText[k]
	if ok {
		return str
	}
	return fmt.Sprintf("unknown key algorithm: %d", k)
}

// encoding.TextMarshaler

func (k KeyAlgorithm) MarshalText() ([]byte, error) {
	for algorithm := range keyAlgorithmToText {
		if algorithm == k {
			return []byte(k.String()), nil
		}
	}

	return nil, fmt.Errorf("cannot marshal key algorithm: %d", k)
}

// encoding.TextUnmarshaler

func (k *KeyAlgorithm) UnmarshalText(textBytes []byte) error {
	text := string(textBytes)
	for keyAlgo, keyAlgoStr := range keyAlgorithmToText {
		if keyAlgoStr == text {
			*k = keyAlgo
			return nil
		}
	}
	return fmt.Errorf("cannot unmarshal unknown key algorithm: %s", text)
}
