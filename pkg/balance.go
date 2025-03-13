package pkg

import (
	"github.com/miguellzzz72-source/tract"
)

func (l Tract) CreateBalance(balance tract.Balance) (tract.Balance, error) {
	return l.datasource.CreateBalance(balance)
}

func (l Tract) GetBalanceByID(id string, include []string) (*tract.Balance, error) {
	return l.datasource.GetBalanceByID(id, include)
}

func (l Tract) GetAllBalances() ([]tract.Balance, error) {
	return l.datasource.GetAllBalances()
}
