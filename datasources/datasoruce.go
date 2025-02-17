package datasources

import (
	"log"

	"github.com/miguellzzz72-source/tract"

	"github.com/miguellzzz72-source/tract/config"
)

type DataSource interface {
	CreateLedger(ledger tract.Ledger) (tract.Ledger, error)
	CreateBalance(balance tract.Balance) (tract.Balance, error)
	RecordTransaction(transaction tract.Transaction) (tract.Transaction, error)
	GetLedger(LedgerID string) (tract.Ledger, error)
	GetBalance(BalanceID string) (tract.Balance, error)
	GetTransaction(TransactionID string) (tract.Transaction, error)
	GetTransactionByRef(reference string) (tract.Transaction, error)
	UpdateBalance(balanceID string, update tract.BalanceUpdate) (tract.BalanceUpdate, error)
}

func NewDataSource(configuration *config.Configuration) DataSource {
	switch configuration.DataSource.Name {
	case "MONGO":
		return newMongoDataSource(configuration.DataSource.DNS)
	case "MYSQL":
		return newRelationalDataSource("mysql", configuration.DataSource.DNS)
	case "POSTGRES":
		return newRelationalDataSource("postgres", configuration.DataSource.DNS)
	default:
		log.Println("datasource not supported. Please use either MONGO, POSTGRES, MYSQL or REDIS")
	}
	return nil
}
