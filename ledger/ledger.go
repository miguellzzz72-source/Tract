package ledger

import (
	"errors"
	"log"
	"time"

	"github.com/miguellzzz72-source/tract"
	"github.com/miguellzzz72-source/tract/config"
	"github.com/miguellzzz72-source/tract/datasources"
)

type ledger struct {
	datasource datasources.DataSource
	config     *config.Configuration
}

func NewLedger() *ledger {
	configuration, err := config.Fetch()
	if err != nil {
		panic(err)
		return nil
	}
	dataSource := datasources.NewDataSource(configuration)
	return &ledger{datasource: dataSource, config: configuration}
}

func (l ledger) verifyTransactionRef(reference string) error {
	return nil
}

func (l ledger) writeToDisk(transaction tract.Transaction) {
	//write to localfile
}

func (l ledger) validateBalance(transaction *tract.Transaction) (tract.Balance, error) {
	balance, err := l.datasource.GetBalance(transaction.BalanceID)
	if err != nil {
		return tract.Balance{}, err
	}
	if balance.Currency != transaction.Currency {
		//todo write flagged transactions table
		return balance, errors.New("currency mismatch")
	}
	return balance, nil
}

func (l ledger) CreateLedger(ledger tract.Ledger) (tract.Ledger, error) {
	ledger.Created = time.Now().UnixNano()
	currentLedger, err := l.datasource.GetLedger(ledger.ID)
	log.Println(currentLedger, err)
	if currentLedger.ID != "" {
		return tract.Ledger{}, errors.New("ledger id already in use")
	}
	return l.datasource.CreateLedger(ledger)
}

func (l ledger) CreateBalance(balance tract.Balance) (tract.Balance, error) {
	balance.Created = time.Now().UnixNano()
	//todo validateBalanceBefore creation. Prevent Duplicate
	return l.datasource.CreateBalance(balance)
}

func (l ledger) validateTransaction(transaction tract.Transaction) (tract.Balance, error) {
	transactionData, err := l.GetTransactionByRef(transaction.Reference)
	if transactionData.ID != "" {
		return tract.Balance{}, errors.New("reference already used")
	} //ensures reference does not exist
	balance, err := l.validateBalance(&transaction)
	if err != nil {
		log.Println("validate balance error", err)
		return tract.Balance{}, err
	} //ensures balance exist
	_, err = l.datasource.GetLedger(balance.LedgerID)
	if err != nil {
		log.Println("get ledger error", err)
		return tract.Balance{}, err
	} //ensure ledger exist

	balance.ComputeNewBalances(&transaction)
	balance.ModificationRef = transaction.ID //set the last balance modifier to the transaction id

	return balance, nil
}

func (l ledger) recordTransaction(LedgerID string, transaction tract.Transaction) error {
	transaction.LedgerID = LedgerID
	transaction, err := l.datasource.RecordTransaction(transaction)
	if err != nil {
		go l.writeToDisk(transaction)
		log.Println("record transaction error", err)
		return err
	}
	return nil
}

func (l ledger) RecordTransaction(transaction tract.Transaction) (tract.Transaction, error) {
	transaction.Defaults()
	balance, err := l.validateTransaction(transaction)
	if err != nil {
		return tract.Transaction{}, err
	}
	err = l.recordTransaction(balance.LedgerID, transaction)
	if err != nil {
		return tract.Transaction{}, err
	}
	_, err = l.datasource.UpdateBalance(transaction.BalanceID, balance)
	if err != nil {
		log.Println("update balance error", err)
		return tract.Transaction{}, err
	}
	return transaction, nil
}

func (l ledger) GetLedger(LedgerID string) (tract.Ledger, error) {
	return l.datasource.GetLedger(LedgerID)
}

func (l ledger) GetBalance(BalanceID string) (tract.Balance, error) {
	return l.datasource.GetBalance(BalanceID)
}

func (l ledger) GetTransaction(TransactionID string) (tract.Transaction, error) {
	return l.datasource.GetTransaction(TransactionID)
}

func (l ledger) GetTransactionByRef(reference string) (tract.Transaction, error) {
	return l.datasource.GetTransactionByRef(reference)
}
