package tract

import "github.com/miguellzzz72-source/tract/model"

func (l *Tract) CreateLedger(ledger model.Ledger) (model.Ledger, error) {
	return l.datasource.CreateLedger(ledger)
}

func (l *Tract) GetAllLedgers() ([]model.Ledger, error) {
	return l.datasource.GetAllLedgers()
}

func (l *Tract) GetLedgerByID(id string) (*model.Ledger, error) {
	return l.datasource.GetLedgerByID(id)
}
