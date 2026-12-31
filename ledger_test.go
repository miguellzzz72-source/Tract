package tract

import (
	"database/sql"
	"encoding/json"
	"log"
	"testing"
	"time"

	"github.com/brianvoe/gofakeit/v6"

	"github.com/miguellzzz72-source/tract/internal/cache"
	"github.com/miguellzzz72-source/tract/model"

	"github.com/miguellzzz72-source/tract/config"

	"github.com/miguellzzz72-source/tract/database"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
)

func newTestDataSource() (database.IDataSource, sqlmock.Sqlmock, error) {
	cnf := &config.Configuration{
		Redis: config.RedisConfig{
			Dns: "localhost:6379",
		},
		Queue: config.QueueConfig{
			WebhookQueue:     "webhook_queue",
			TransactionQueue: "transaction_queue",
			IndexQueue:       "index_queue",
			NumberOfQueues:   1,
		},
		Server:             config.ServerConfig{SecretKey: "some-secret"},
		TokenizationSecret: "12345678901234567890123456789012",
		AccountNumberGeneration: config.AccountNumberGenerationConfig{
			HttpService: config.AccountGenerationHttpService{
				Url: "http://example.com/generateAccount",
			},
		},
	}

	config.ConfigStore.Store(cnf)
	db, mock, err := sqlmock.New()
	if err != nil {
		log.Printf("an error '%s' was not expected when opening a stub database Connection", err)
	}
	newCache, err := cache.NewCache()
	if err != nil {
		log.Printf("an error '%s' was not expected", err)
	}
	return &database.Datasource{Conn: db, Cache: newCache}, mock, nil
}

func TestCreateLedger(t *testing.T) {
	datasource, mock, err := newTestDataSource()
	if err != nil {
		t.Fatalf("Error creating test data source: %s", err)
	}

	d, err := NewTract(datasource)
	if err != nil {
		t.Fatalf("Error creating Tract instance: %s", err)
	}

	ledger := model.Ledger{Name: "Test Ledger", MetaData: map[string]interface{}{"key": "value"}}
	metaDataJSON, _ := json.Marshal(ledger.MetaData)

	// Set expectations on mock
	mock.ExpectExec("INSERT INTO tract.ledgers").
		WithArgs(metaDataJSON, ledger.Name, sqlmock.AnyArg(), "").
		WillReturnResult(sqlmock.NewResult(1, 1))

	// Execute the test function
	result, err := d.CreateLedger(ledger)
	// Assertions
	assert.NoError(t, err)
	assert.NotEmpty(t, result.LedgerID)
	assert.WithinDuration(t, time.Now(), result.CreatedAt, time.Second)
	assert.Contains(t, result.LedgerID, "ldg_")

	// Check if all expectations were met
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestGetAllLedgers(t *testing.T) {
	datasource, mock, err := newTestDataSource()
	if err != nil {
		t.Fatalf("Error creating test data source: %s", err)
	}

	d, err := NewTract(datasource)
	if err != nil {
		t.Fatalf("Error creating Tract instance: %s", err)
	}

	rows := sqlmock.NewRows([]string{"ledger_id", "name", "created_at", "meta_data"}).
		AddRow("ldg_1234567", "general ledger", time.Now(), `{"key":"value"}`)

	mock.ExpectQuery("SELECT ledger_id, name, created_at, meta_data FROM tract.ledgers WHERE owner_id = 'default' ORDER BY created_at DESC LIMIT \\$1 OFFSET \\$2").
		WithArgs(1, 1).
		WillReturnRows(rows)

	result, err := d.GetAllLedgers(1, 1)

	assert.NoError(t, err)
	assert.Len(t, result, 1)
	assert.Equal(t, "ldg_1234567", result[0].LedgerID)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestGetLedgerByID(t *testing.T) {
	datasource, mock, err := newTestDataSource()
	if err != nil {
		t.Fatalf("Error creating test data source: %s", err)
	}

	d, err := NewTract(datasource)
	if err != nil {
		t.Fatalf("Error creating Tract instance: %s", err)
	}
	testID := gofakeit.UUID()
	row := sqlmock.NewRows([]string{"ledger_id", "name", "created_at", "meta_data", "owner_id"}).
		AddRow(testID, "test-name", time.Now(), `{"key":"value"}`, "default")

	mock.ExpectQuery("SELECT ledger_id, name, created_at, meta_data, owner_id FROM tract.ledgers WHERE ledger_id =").
		WithArgs(testID).
		WillReturnRows(row)

	result, err := d.GetLedgerByID(testID)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, testID, result.LedgerID)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestUpdateLedger(t *testing.T) {
	datasource, mock, err := newTestDataSource()
	if err != nil {
		t.Fatalf("Error creating test data source: %s", err)
	}

	d, err := NewTract(datasource)
	if err != nil {
		t.Fatalf("Error creating Tract instance: %s", err)
	}

	testID := "ldg_1234567"
	originalName := "Original Ledger"
	newName := "Updated Ledger"
	testTime := time.Now()

	// Mock the GetLedgerByID call first (called by UpdateLedger)
	row := sqlmock.NewRows([]string{"ledger_id", "name", "created_at", "meta_data", "owner_id"}).
		AddRow(testID, originalName, testTime, `{"key":"value"}`, "default")

	mock.ExpectQuery("SELECT ledger_id, name, created_at, meta_data, owner_id FROM tract.ledgers WHERE ledger_id =").
		WithArgs(testID).
		WillReturnRows(row)

	// Mock the UPDATE query
	mock.ExpectExec("UPDATE tract.ledgers SET name = \\$1 WHERE ledger_id = \\$2").
		WithArgs(newName, testID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	result, err := d.UpdateLedger(testID, newName)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, testID, result.LedgerID)
	assert.Equal(t, newName, result.Name)
	assert.Equal(t, testTime, result.CreatedAt)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestUpdateLedgerNotFound(t *testing.T) {
	datasource, mock, err := newTestDataSource()
	if err != nil {
		t.Fatalf("Error creating test data source: %s", err)
	}

	d, err := NewTract(datasource)
	if err != nil {
		t.Fatalf("Error creating Tract instance: %s", err)
	}

	testID := "ldg_nonexistent"
	newName := "Updated Ledger"

	// Mock the GetLedgerByID call to return no rows (ledger not found)
	mock.ExpectQuery("SELECT ledger_id, name, created_at, meta_data, owner_id FROM tract.ledgers WHERE ledger_id =").
		WithArgs(testID).
		WillReturnError(sql.ErrNoRows)

	result, err := d.UpdateLedger(testID, newName)

	assert.Error(t, err)
	assert.Nil(t, result)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}
