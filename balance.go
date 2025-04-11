package tract

import (
	"fmt"
	"math"

	"github.com/miguellzzz72-source/tract/internal/notification"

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
			data := map[string]interface{}{
				"event": "balance.monitor",
				"data":  monitor,
			}
			notification.WebhookNotification(data)
		}
	}

}

func (l Tract) applyFraudScore(balance *model.Balance, amount int64) float64 {
	bt := l.bt
	bt.Mutex.Lock()
	defer bt.Mutex.Unlock()

	oldBalance, exists := bt.Balances[balance.BalanceID]

	if exists && (oldBalance.CreditBalance != balance.CreditBalance || oldBalance.DebitBalance != balance.DebitBalance) {
		bt.Frequencies[balance.BalanceID]++
	}

	bt.Balances[balance.BalanceID] = balance

	changeFrequency := float64(bt.Frequencies[balance.BalanceID])
	transactionAmount := float64(amount)
	currentBalance := float64(balance.Balance)
	creditBalance := float64(balance.CreditBalance)
	debitBalance := float64(balance.DebitBalance)

	return ComputeFraudScore(changeFrequency, transactionAmount, currentBalance, creditBalance, debitBalance)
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

// ApplyFraudScore updates the balance and computes the fraud score
func (l Tract) ApplyFraudScore(transaction *model.Transaction, sourceBalance, destinationBalance *model.Balance) float64 {
	fmt.Println(l.applyFraudScore(destinationBalance, transaction.Amount))
	fmt.Println(l.applyFraudScore(sourceBalance, transaction.Amount))
	return 0 //todo rewrite
}

// Normalize function to scale values between 0 and 1
func normalize(value, min, max float64) float64 {
	return (value - min) / (max - min)
}

// ComputeFraudScore computes a fraud score based on various parameters
func ComputeFraudScore(changeFrequency, transactionAmount, currentBalance, creditBalance, debitBalance float64) float64 {
	normalizedChangeFrequency := normalize(changeFrequency, 0, maxChangeFrequency)
	normalizedTransactionAmount := normalize(transactionAmount, 0, maxTransactionAmount)
	normalizedCurrentBalance := normalize(currentBalance, 0, maxBalance)
	normalizedCreditBalance := normalize(creditBalance, 0, maxCreditBalance)
	normalizedDebitBalance := normalize(debitBalance, 0, maxDebitBalance)

	//ensure they sum up to 1
	weightChangeFrequency := 0.3
	weightTransactionAmount := 0.3
	weightCurrentBalance := 0.1
	weightCreditBalance := 0.1
	weightDebitBalance := 0.2

	fraudScore := normalizedChangeFrequency*weightChangeFrequency +
		normalizedTransactionAmount*weightTransactionAmount +
		normalizedCurrentBalance*weightCurrentBalance +
		normalizedCreditBalance*weightCreditBalance +
		normalizedDebitBalance*weightDebitBalance

	return math.Max(0, math.Min(fraudScore, 1))
}
