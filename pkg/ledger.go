package pkg

import (
	"github.com/miguellzzz72-source/tract"
)

func (l Tract) CreateLedger(ledger tract.Ledger) (tract.Ledger, error) {
	return l.datasource.CreateLedger(ledger)
}

func (l Tract) GetAllLedgers() ([]tract.Ledger, error) {
	return l.datasource.GetAllLedgers()
}

func (l Tract) GetLedgerByID(id string) (*tract.Ledger, error) {
	return l.datasource.GetLedgerByID(id)
}
