package ledger

import (
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/datasources"
)

type service struct {
	datasources.DataSource
	config *config.Configuration
}

func NewLedgerService() *service {
	configuration, err := config.Fetch()
	if err != nil {
		panic(err)
		return nil
	}
	dataSource := datasources.NewDataSource(configuration)
	return &service{DataSource: dataSource, config: configuration}
}
