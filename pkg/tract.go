package pkg

import (
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/datasources"
)

type Tract struct {
	datasource datasources.DataSource
	config     *config.Configuration
}

func NewTract() (*Tract, error) {
	configuration, err := config.Fetch()
	if err != nil {
		return nil, err
	}
	db, err := datasources.NewDataSource(configuration)
	if err != nil {
		return nil, err
	}

	newTract := &Tract{datasource: db, config: configuration}
	go newTract.ProcessTransactionFromQueue()
	newTract.GetScheduledTransaction()
	return newTract, nil
}
