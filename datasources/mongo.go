package datasources

import (
	"context"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/bson"

	tract "github.com/miguellzzz72-source/tract"
	"github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

//TODO validate db dns format and ensure it's a mongodb dns

func connectMongo(dns string) *mongo.Client {
	if dns == "" {
		dns = "mongodb://localhost:27017"
	}
	client, _ := mongo.NewClient(options.Client().ApplyURI(dns))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	err := client.Connect(ctx)

	if err != nil {
		log.Println("mongodb connection error ❌", err)
		return nil
	}

	err = client.Ping(context.Background(), nil)
	if err != nil {
		log.Println("mongodb connection error ❌", err)
		return nil
	}
	logrus.Println("mongodb  connected ✅")
	return client
}

type mongoDataSource struct {
	conn *mongo.Client
}

func (m mongoDataSource) getCollection(db, collection string) *mongo.Collection {
	return m.conn.Database(db).Collection(collection)
}

func newMongoDataSource(dns string) DataSource {
	return &mongoDataSource{conn: connectMongo(dns)}
}

func (m mongoDataSource) CreateLedger(ledger tract.Ledger) (tract.Ledger, error) {
	coll := m.getCollection("tract", "ledgers")

	_, err := coll.InsertOne(context.Background(), ledger)

	if err != nil {
		return tract.Ledger{}, err
	}

	return ledger, nil
}

func (m mongoDataSource) CreateBalance(balance tract.Balance) (tract.Balance, error) {
	coll := m.getCollection("tract", "balances")

	_, err := coll.InsertOne(context.Background(), balance)

	if err != nil {
		return tract.Balance{}, err
	}

	return balance, nil
}

func (m mongoDataSource) RecordTransaction(transaction tract.Transaction) (tract.Transaction, error) {
	coll := m.getCollection("tract", "transactions")

	_, err := coll.InsertOne(context.Background(), transaction)

	if err != nil {
		return tract.Transaction{}, err
	}

	return transaction, nil
}

func (m mongoDataSource) GetLedger(LedgerID string) (tract.Ledger, error) {
	coll := m.getCollection("tract", "ledgers")

	var ledger tract.Ledger

	err := coll.FindOne(context.Background(), bson.M{"id": LedgerID}).Decode(&ledger)
	if err != nil {
		return tract.Ledger{}, err
	}

	return ledger, nil
}

func (m mongoDataSource) GetBalance(BalanceID string) (tract.Balance, error) {
	coll := m.getCollection("tract", "balances")

	var balance tract.Balance

	err := coll.FindOne(context.Background(), bson.M{"id": BalanceID}).Decode(&balance)
	if err != nil {
		return tract.Balance{}, err
	}

	return balance, nil
}

func (m mongoDataSource) GetTransaction(TransactionID string) (tract.Transaction, error) {
	coll := m.getCollection("tract", "transactions")

	var transaction tract.Transaction

	err := coll.FindOne(context.Background(), bson.M{"id": TransactionID}).Decode(&transaction)
	if err != nil {
		return tract.Transaction{}, err
	}

	return transaction, nil
}

func (m mongoDataSource) GetTransactionByRef(reference string) (tract.Transaction, error) {
	coll := m.getCollection("tract", "transactions")

	var transaction tract.Transaction

	err := coll.FindOne(context.Background(), bson.M{"reference": reference}).Decode(&transaction)
	if err != nil {
		return tract.Transaction{}, err
	}

	return transaction, nil
}

func (m mongoDataSource) UpdateBalance(balanceID string, update tract.Balance) (tract.Balance, error) {
	coll := m.getCollection("tract", "balances")

	err := coll.FindOneAndUpdate(context.Background(), bson.M{"id": balanceID}, bson.M{"$set": update}).Decode(&update)

	if err != nil {
		return tract.Balance{}, err
	}

	return update, nil
}
