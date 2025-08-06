package tract

import (
	"context"

	"github.com/miguellzzz72-source/tract/model"
)

type MockTract struct {
	Tract
	mockGetTransaction func(string) (*model.Transaction, error)
}

func (m *MockTract) GetTransaction(id string) (*model.Transaction, error) {
	if m.mockGetTransaction != nil {
		return m.mockGetTransaction(id)
	}
	return m.Tract.GetTransaction(context.Background(), id)
}
