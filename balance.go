package tract

import (
	"fmt"

	"github.com/miguellzzz72-source/tract/model"
)

// Max constants for normalization
const (
	maxChangeFrequency   = 10.0
	maxTransactionAmount = 100000
	maxBalance           = 500000
	maxCreditBalance     = 1000000
	maxDebitBalance      = 700000
)

func NewBalanceTracker() *model.BalanceTracker {
	return &model.BalanceTracker{
		Balances:    make(map[string]*model.Balance),
		Frequencies: make(map[string]int),
	}
}

func (l Tract) checkBalanceMonitors(updatedBalance *model.Balance) {
	// Fetch monitors for this balance using datasource
	monitors, _ := l.datasource.GetBalanceMonitors(updatedBalance.BalanceID)
	// Check each monitor's condition
	for _, monitor := range monitors {
		if monitor.CheckCondition(updatedBalance) {
			fmt.Printf("Condition met for balance: %s\n", monitor.MonitorID)

		}
	}

}

// Function to handle fetching or creating balance by indicator
func (l Tract) getOrCreateBalanceByIndicator(indicator string) (*model.Balance, error) {
	balance, err := l.datasource.GetBalanceByIndicator(indicator)
	if err != nil {
		balance = &model.Balance{
			Indicator: indicator,
			LedgerID:  GeneralLedgerID,
		}
		// Save the new balance to the datasource
		newBalance, err := l.datasource.CreateBalance(*balance)
		if err != nil {
			return nil, err
		}

		return &newBalance, nil
	}
	return balance, nil
}

func (l Tract) CreateBalance(balance model.Balance) (model.Balance, error) {
	return l.datasource.CreateBalance(balance)
}

func (l Tract) GetBalanceByID(id string, include []string) (*model.Balance, error) {
	return l.datasource.GetBalanceByID(id, include)
}

func (l Tract) GetAllBalances() ([]model.Balance, error) {
	return l.datasource.GetAllBalances()
}

func (l Tract) CreateMonitor(monitor model.BalanceMonitor) (model.BalanceMonitor, error) {
	return l.datasource.CreateMonitor(monitor)
}

func (l Tract) GetMonitorByID(id string) (*model.BalanceMonitor, error) {
	return l.datasource.GetMonitorByID(id)
}

func (l Tract) GetAllMonitors() ([]model.BalanceMonitor, error) {
	return l.datasource.GetAllMonitors()
}

func (l Tract) GetBalanceMonitors(balanceId string) ([]model.BalanceMonitor, error) {
	return l.datasource.GetBalanceMonitors(balanceId)
}

func (l Tract) UpdateMonitor(monitor *model.BalanceMonitor) error {
	return l.datasource.UpdateMonitor(monitor)
}

func (l Tract) DeleteMonitor(id string) error {
	return l.datasource.DeleteMonitor(id)
}
