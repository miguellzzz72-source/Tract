package pkg

import (
	"database/sql"
	"errors"

	"github.com/miguellzzz72-source/tract"
)

func (l Tract) validateBlnCurrency(transaction *tract.Transaction) (tract.Balance, error) {
	balance, err := l.datasource.GetBalanceByID(transaction.BalanceID)
	if err != nil {
		return *balance, err
	}
	if balance.Currency != transaction.Currency {
		//todo write flagged transactions table
		return *balance, errors.New("currency mismatch")
	}
	return *balance, nil
}

func (l Tract) validateTxnAndReturnBalance(transaction tract.Transaction) (tract.Balance, error) {
	txn, err := l.GetTransactionByRef(transaction.Reference)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return tract.Balance{}, err
	}

	if errors.Is(err, nil) && txn.ID != 0 {
		return tract.Balance{}, errors.New("reference already used")
	}

	balance, err := l.validateBlnCurrency(&transaction)
	if err != nil {
		return tract.Balance{}, err
	}
	_, err = l.datasource.GetLedgerByID(balance.LedgerID)
	if err != nil {
		return tract.Balance{}, err
	}

	return balance, nil
}

func (l Tract) recordTransaction(LedgerID int64, transaction tract.Transaction) error {
	transaction.LedgerID = LedgerID
	transaction, err := l.datasource.RecordTransaction(transaction)
	if err != nil {
		return err
	}
	return nil
}

func (l Tract) RecordTransaction(transaction tract.Transaction) (tract.Transaction, error) {
	balance, err := l.validateTxnAndReturnBalance(transaction)
	if err != nil {
		return tract.Transaction{}, err
	}

	err = balance.UpdateBalances(&transaction)
	if err != nil {
		return tract.Transaction{}, err
	}

	balance.ModificationRef = transaction.ID //update the balance with the last transaction id that modified it.
	err = l.recordTransaction(balance.LedgerID, transaction)
	if err != nil {
		return tract.Transaction{}, err
	}

	err = l.datasource.UpdateBalance(&balance)
	if err != nil {
		return tract.Transaction{}, err
	}

	return transaction, nil
}

func (l Tract) GetTransaction(TransactionID string) (tract.Transaction, error) {
	return l.datasource.GetTransaction(TransactionID)
}

func (l Tract) GetTransactionByRef(reference string) (tract.Transaction, error) {
	return l.datasource.GetTransactionByRef(reference)
}

func (l Tract) UpdateTransactionStatus(id string, status string) error {
	return l.datasource.UpdateTransactionStatus(id, status)
}

func (l Tract) GroupTransactionsByCurrency() (map[string]struct {
	TotalAmount int64 `json:"total_amount"`
}, error) {
	return l.datasource.GroupTransactionsByCurrency()
}
