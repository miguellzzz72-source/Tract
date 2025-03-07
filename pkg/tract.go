package pkg

import (
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/datasources"
)

type Tract struct {
	datasource datasources.DataSource
	config     *config.Configuration
}

func NewTract() *Tract {
	configuration, err := config.Fetch()
	if err != nil {
		panic(err)
	}
	return &Tract{datasource: datasources.NewDataSource(configuration), config: configuration}
}
