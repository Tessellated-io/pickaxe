package rpc

type account struct {
	address       string
	accountNumber uint64
	sequence      uint64
}

var _ Account = (*account)(nil)

func newAccount(address string, accountNumber uint64, sequence uint64) *account {
	a := &account{
		address:       address,
		accountNumber: accountNumber,
		sequence:      sequence,
	}
	return a
}

// Account

func (a *account) AccountNumber() uint64 {
	return a.accountNumber
}

func (a *account) Address() string {
	return a.address
}

func (a *account) Sequence() uint64 {
	return a.sequence
}

// fmt.Stringer

func (a *account) String() string {
	return a.address
}
