package datasources

import (
	"context"
	"database/sql"
	"log"

	"github.com/miguellzzz72-source/tract"

	"github.com/uptrace/bun/dialect/mssqldialect"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/uptrace/bun"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
)

func connectRelational(driver, dns string) *sql.DB {
	db, err := sql.Open(driver, dns)
	if err != nil {
		panic(err)
	}
	err = db.Ping()
	if err != nil {
		log.Printf("%s connection error ❌: %v", driver, err)
		return nil
	}
	return db
}

type relationalDB struct {
	conn *sql.DB
	orm  *bun.DB
}

func createTables(orm *bun.DB) error {
	_, err := orm.NewCreateTable().Model((*tract.Ledger)(nil)).Exec(context.Background())

	if err != nil {
		return err
	}

	_, err = orm.NewCreateTable().Model((*tract.Balance)(nil)).Exec(context.Background())

	if err != nil {
		return err
	}

	_, err = orm.NewCreateTable().Model((*tract.Transaction)(nil)).Exec(context.Background())
	if err != nil {
		return err
	}
	return nil

}

func newRelationalDataSource(db, dns string) DataSource {
	connect := connectRelational(db, dns)

	orm := bun.NewDB(connect, mssqldialect.New())

	if db == "postgres" {
		orm = bun.NewDB(connect, pgdialect.New())
	}

	err := createTables(orm)

	if err != nil {
		panic(err)
	}

	return &relationalDB{conn: connect, orm: orm}
}

func (p relationalDB) CreateLedger(ledger tract.Ledger) (tract.Ledger, error) {
	_, err := p.orm.NewInsert().Model(&ledger).Returning("*").Exec(context.Background())
	if err != nil {
		return tract.Ledger{}, err
	}
	return ledger, nil
}

func (p relationalDB) CreateBalance(balance tract.Balance) (tract.Balance, error) {
	_, err := p.orm.NewInsert().Model(&balance).Exec(context.Background())
	if err != nil {
		return tract.Balance{}, err
	}
	return balance, nil
}

func (p relationalDB) RecordTransaction(transaction tract.Transaction) (tract.Transaction, error) {
	_, err := p.orm.NewInsert().Model(&transaction).Exec(context.Background())
	if err != nil {
		return tract.Transaction{}, err
	}
	return transaction, nil
}

func (p relationalDB) GetLedger(LedgerID string) (tract.Ledger, error) {
	var ledger tract.Ledger
	err := p.orm.NewSelect().Model(&ledger).Where("id = ?", LedgerID).Scan(context.Background())
	if err != nil {
		return tract.Ledger{}, err
	}

	return ledger, nil
}

func (p relationalDB) GetBalance(BalanceID string) (tract.Balance, error) {
	var balance tract.Balance

	err := p.orm.NewSelect().Model(&balance).Where("id = ?", BalanceID).Scan(context.Background())
	if err != nil {
		return tract.Balance{}, err
	}

	return balance, nil
}

func (p relationalDB) GetTransaction(TransactionID string) (tract.Transaction, error) {
	var transaction tract.Transaction

	err := p.orm.NewSelect().Model(&transaction).Where("id = ?", TransactionID).Scan(context.Background())
	if err != nil {
		return tract.Transaction{}, err
	}

	return transaction, nil
}

func (p relationalDB) GetTransactionByRef(reference string) (tract.Transaction, error) {
	var transaction tract.Transaction

	err := p.orm.NewSelect().Model(&transaction).Where("reference = ?", reference).Scan(context.Background())
	if err != nil {
		return tract.Transaction{}, err
	}

	return transaction, nil
}

func (p relationalDB) UpdateBalance(balanceID string, update tract.Balance) (tract.Balance, error) {
	_, err := p.orm.NewUpdate().
		Model(&update).
		Where("id = ?", balanceID).
		Exec(context.Background())

	if err != nil {
		return tract.Balance{}, err
	}

	return update, nil
}
