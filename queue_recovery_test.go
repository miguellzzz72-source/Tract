package tract

import (
	"context"
	"testing"

	dbmocks "github.com/miguellzzz72-source/tract/database/mocks"
	"github.com/miguellzzz72-source/tract/internal/hotpairs"
	"github.com/miguellzzz72-source/tract/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestNewQueuedTransactionRecoveryProcessor_UsesSingleWorker(t *testing.T) {
	processor := NewQueuedTransactionRecoveryProcessor(&Tract{})

	assert.Equal(t, 1, processor.maxWorkers)
	assert.Equal(t, 100, processor.batchSize)
}

func TestProcessStuckTransaction_UsesCoalescingBeforeDirectReplay(t *testing.T) {
	mockDS := &dbmocks.MockDataSource{}
	tract := &Tract{datasource: mockDS}
	processor := NewQueuedTransactionRecoveryProcessor(tract)

	stuckTxn := &model.Transaction{
		TransactionID: "txn_parent",
		Reference:     "ref_1",
		Source:        "bln_source",
		Destination:   "bln_dest",
		Currency:      "USD",
		Status:        StatusQueued,
		MetaData:      map[string]interface{}{},
	}

	var recorded bool
	processor.tryBatch = func(ctx context.Context, txn *model.Transaction) (bool, error) {
		return true, nil
	}
	processor.tryHotBatch = func(ctx context.Context, txn *model.Transaction) (bool, error) {
		t.Fatalf("hot lane coalescing should not be used for normal lane recovery")
		return false, nil
	}
	processor.recordTransaction = func(ctx context.Context, txn *model.Transaction) (*model.Transaction, error) {
		recorded = true
		return txn, nil
	}

	mockDS.On("UpdateTransactionMetadata", mock.Anything, stuckTxn.TransactionID, mock.MatchedBy(func(metadata map[string]interface{}) bool {
		return metadata["recovery_status"] == "recovered" && metadata["recovery_attempts"] == 1
	})).Return(nil).Once()

	err := processor.processStuckTransaction(context.Background(), stuckTxn)
	assert.NoError(t, err)
	assert.False(t, recorded)
	mockDS.AssertExpectations(t)
}

func TestProcessStuckTransaction_UsesHotLaneCoalescingWhenMarkedHot(t *testing.T) {
	mockDS := &dbmocks.MockDataSource{}
	tract := &Tract{datasource: mockDS}
	processor := NewQueuedTransactionRecoveryProcessor(tract)

	stuckTxn := &model.Transaction{
		TransactionID: "txn_parent",
		Reference:     "ref_1",
		Source:        "bln_source",
		Destination:   "bln_dest",
		Currency:      "USD",
		Status:        StatusQueued,
		MetaData: map[string]interface{}{
			hotpairs.QueueLaneMetaKey: hotpairs.LaneHot,
		},
	}

	var normalBatchCalled bool
	var recorded bool
	processor.tryBatch = func(ctx context.Context, txn *model.Transaction) (bool, error) {
		normalBatchCalled = true
		return false, nil
	}
	processor.tryHotBatch = func(ctx context.Context, txn *model.Transaction) (bool, error) {
		return true, nil
	}
	processor.recordTransaction = func(ctx context.Context, txn *model.Transaction) (*model.Transaction, error) {
		recorded = true
		return txn, nil
	}

	mockDS.On("UpdateTransactionMetadata", mock.Anything, stuckTxn.TransactionID, mock.MatchedBy(func(metadata map[string]interface{}) bool {
		return metadata["recovery_status"] == "recovered" && metadata["recovery_attempts"] == 1
	})).Return(nil).Once()

	err := processor.processStuckTransaction(context.Background(), stuckTxn)
	assert.NoError(t, err)
	assert.False(t, normalBatchCalled)
	assert.False(t, recorded)
	mockDS.AssertExpectations(t)
}

func TestProcessStuckTransaction_FallsBackToDirectReplayWhenBatchNotHandled(t *testing.T) {
	mockDS := &dbmocks.MockDataSource{}
	tract := &Tract{datasource: mockDS}
	processor := NewQueuedTransactionRecoveryProcessor(tract)

	stuckTxn := &model.Transaction{
		TransactionID: "txn_parent",
		Reference:     "ref_1",
		Source:        "bln_source",
		Destination:   "bln_dest",
		Currency:      "USD",
		Status:        StatusQueued,
		MetaData:      map[string]interface{}{},
	}

	var recorded bool
	processor.tryBatch = func(ctx context.Context, txn *model.Transaction) (bool, error) {
		return false, nil
	}
	processor.tryHotBatch = func(ctx context.Context, txn *model.Transaction) (bool, error) {
		t.Fatalf("hot lane coalescing should not be used for normal lane recovery")
		return false, nil
	}
	processor.recordTransaction = func(ctx context.Context, txn *model.Transaction) (*model.Transaction, error) {
		recorded = true
		return txn, nil
	}

	mockDS.On("UpdateTransactionMetadata", mock.Anything, stuckTxn.TransactionID, mock.MatchedBy(func(metadata map[string]interface{}) bool {
		return metadata["recovery_status"] == "recovered" && metadata["recovery_attempts"] == 1
	})).Return(nil).Once()

	err := processor.processStuckTransaction(context.Background(), stuckTxn)
	assert.NoError(t, err)
	assert.True(t, recorded)
	mockDS.AssertExpectations(t)
}
