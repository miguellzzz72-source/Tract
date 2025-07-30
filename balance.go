package tract

import (
	"context"
	"fmt"

	"github.com/miguellzzz72-source/tract/internal/notification"

	"github.com/miguellzzz72-source/tract/model"
)

func NewBalanceTracker() *model.BalanceTracker {
	return &model.BalanceTracker{
		Balances:    make(map[string]*model.Balance),
		Frequencies: make(map[string]int),
	}
}

func (l *Tract) checkBalanceMonitors(updatedBalance *model.Balance) {
	// Fetch monitors for this balance using datasource
	monitors, _ := l.datasource.GetBalanceMonitors(updatedBalance.BalanceID)
	// Check each monitor's condition
	for _, monitor := range monitors {
		if monitor.CheckCondition(updatedBalance) {
			fmt.Printf("Condition met for balance: %s\n", monitor.MonitorID)
			go func(monitor model.BalanceMonitor) {
				err := SendWebhook(NewWebhook{
					Event:   "balance.monitor",
					Payload: monitor,
				})
				if err != nil {
					notification.NotifyError(err)
					return
				}

			}(monitor)

		}
	}

}

func (l *Tract) getOrCreateBalanceByIndicator(indicator, currency string) (*model.Balance, error) {
	balance, err := l.datasource.GetBalanceByIndicator(indicator, currency)
	if err != nil {
		balance = &model.Balance{
			Indicator: indicator,
			LedgerID:  GeneralLedgerID,
			Currency:  currency,
		}
		_, err := l.CreateBalance(*balance)
		if err != nil {
			return nil, err
		}
		balance, err = l.datasource.GetBalanceByIndicator(indicator, currency)
		if err != nil {
			return nil, err
		}
		return balance, nil
	}
	return balance, nil
}

func (l *Tract) postBalanceActions(_ context.Context, balance *model.Balance) {
	go func() {
		err := l.queue.queueIndexData(balance.BalanceID, "balances", balance)
		if err != nil {
			notification.NotifyError(err)
		}
		err = SendWebhook(NewWebhook{
			Event:   "balance.created",
			Payload: balance,
		})
		if err != nil {
			notification.NotifyError(err)
		}
	}()
}

func (l *Tract) CreateBalance(balance model.Balance) (model.Balance, error) {
	balance, err := l.datasource.CreateBalance(balance)
	if err != nil {
		return model.Balance{}, err
	}
	l.postBalanceActions(context.Background(), &balance)
	return balance, nil
}

func (l *Tract) GetBalanceByID(id string, include []string) (*model.Balance, error) {
	return l.datasource.GetBalanceByID(id, include)
}

func (l *Tract) GetAllBalances() ([]model.Balance, error) {
	return l.datasource.GetAllBalances()
}

func (l *Tract) CreateMonitor(monitor model.BalanceMonitor) (model.BalanceMonitor, error) {
	amount := int64(monitor.Condition.Value * monitor.Condition.Precision) //apply precision to value
	amountBigInt := model.Int64ToBigInt(amount)
	monitor.Condition.PreciseValue = amountBigInt
	return l.datasource.CreateMonitor(monitor)
}

func (l *Tract) GetMonitorByID(id string) (*model.BalanceMonitor, error) {
	return l.datasource.GetMonitorByID(id)
}

func (l *Tract) GetAllMonitors() ([]model.BalanceMonitor, error) {
	return l.datasource.GetAllMonitors()
}

func (l *Tract) GetBalanceMonitors(balanceId string) ([]model.BalanceMonitor, error) {
	return l.datasource.GetBalanceMonitors(balanceId)
}

func (l *Tract) UpdateMonitor(monitor *model.BalanceMonitor) error {
	return l.datasource.UpdateMonitor(monitor)
}

func (l *Tract) DeleteMonitor(id string) error {
	return l.datasource.DeleteMonitor(id)
}
