package rpc

import (
	"fmt"
	"math/big"

	"github.com/dustin/go-humanize"
)

type coin struct {
	denom  string
	amount *big.Int
}

var _ Coin = (*coin)(nil)

func newCoin(denom string, amount *big.Int) *coin {
	c := &coin{
		denom:  denom,
		amount: new(big.Int).Set(amount),
	}
	return c
}

// Coin

func (c *coin) Amount() *big.Int {
	return new(big.Int).Set(c.amount)
}

func (c *coin) Denom() string {
	return c.denom
}

// fmt.Stringer

func (c *coin) String() string {
	return fmt.Sprintf("%s %s", humanize.BigComma(c.amount), c.denom)
}
