package gas

type gasParameters struct {
	gasPrice  float64
	gasFactor float64
	feeDenom  string
}

var _ GasParameters = (*gasParameters)(nil)

func NewGasParameters(gasPrice float64, gasFactor float64, feeDenom string) GasParameters {
	g := &gasParameters{
		gasPrice:  gasPrice,
		gasFactor: gasFactor,
		feeDenom:  feeDenom,
	}
	return g
}

// GasParameters

func (g *gasParameters) Denom() string {
	return g.feeDenom
}

func (g *gasParameters) GasFactor() float64 {
	return g.gasFactor
}

func (g *gasParameters) GasPrice() float64 {
	return g.gasPrice
}

func (g *gasParameters) Clone() GasParameters {
	return NewGasParameters(g.gasPrice, g.gasFactor, g.feeDenom)
}
