package tract

import (
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/database"
	"github.com/miguellzzz72-source/tract/model"
)

type Tract struct {
	datasource database.IDataSource
	config     *config.Configuration
	bt         *model.BalanceTracker
}

func NewTract(db database.IDataSource) (*Tract, error) {
	configuration, err := config.Fetch()
	if err != nil {
		return nil, err
	}

	bt := NewBalanceTracker()
	newTract := &Tract{datasource: db, config: configuration, bt: bt}
	go newTract.ProcessTransactionFromQueue()
	newTract.GetScheduledTransaction()
	return newTract, nil
}
