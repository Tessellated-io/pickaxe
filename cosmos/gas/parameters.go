package gas

type parameters struct {
	gasPrice  float64
	gasFactor float64
	feeDenom  string
}

var _ Parameters = (*parameters)(nil)

func NewParameters(gasPrice float64, gasFactor float64, feeDenom string) Parameters {
	g := &parameters{
		gasPrice:  gasPrice,
		gasFactor: gasFactor,
		feeDenom:  feeDenom,
	}
	return g
}

// GasParameters

func (g *parameters) Denom() string {
	return g.feeDenom
}

func (g *parameters) GasFactor() float64 {
	return g.gasFactor
}

func (g *parameters) GasPrice() float64 {
	return g.gasPrice
}

func (g *parameters) Clone() Parameters {
	return NewParameters(g.gasPrice, g.gasFactor, g.feeDenom)
}
