package types

import (
	"fmt"
	"strings"
)

type ChainId interface {
	String() string
	IsEqual(other ChainId) bool
	Clone() ChainId

	getValue() string
}

type chainId struct {
	value string
}

var _ ChainId = (*chainId)(nil)

func NewChainId(value string) (ChainId, error) {
	normalized := strings.TrimSpace(value)
	if strings.EqualFold(normalized, "") {
		return nil, ErrEmptyChainId
	}

	chainId := &chainId{
		value: normalized,
	}

	return chainId, nil
}

func (c *chainId) String() string {
	return c.value
}

func (c *chainId) IsEqual(other ChainId) bool {
	if other == nil {
		return false
	}

	return c.getValue() == other.getValue()
}

func (c *chainId) Clone() ChainId {
	cloned, err := NewChainId(c.value)
	if err != nil {
		panic(fmt.Errorf("unreachable error when cloning chainId: %w", err))
	}
	return cloned
}

func (c *chainId) getValue() string {
	return c.value
}
