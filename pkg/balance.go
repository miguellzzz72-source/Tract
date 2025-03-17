package pkg

import (
	"fmt"
	"log"

	"github.com/miguellzzz72-source/tract"
)

func (l Tract) checkBalanceMonitors(updatedBalance *tract.Balance) {
	// Fetch monitors for this balance using datasource
	monitors, err := l.datasource.GetBalanceMonitors(updatedBalance.BalanceID)
	if err != nil {
		log.Println("Error: Unable to get balance monitors")
	}

	// Check each monitor's condition
	for _, monitor := range monitors {
		if monitor.CheckCondition(updatedBalance) {
			fmt.Printf("Condition met for balance: %s\n", monitor.MonitorID)
			// Here, you can also add logic to send notifications or take other actions.
		}
	}

}

func (l Tract) CreateBalance(balance tract.Balance) (tract.Balance, error) {
	return l.datasource.CreateBalance(balance)
}

func (l Tract) GetBalanceByID(id string, include []string) (*tract.Balance, error) {
	return l.datasource.GetBalanceByID(id, include)
}

func (l Tract) GetAllBalances() ([]tract.Balance, error) {
	return l.datasource.GetAllBalances()
}

func (l Tract) CreateMonitor(monitor tract.BalanceMonitor) (tract.BalanceMonitor, error) {
	return l.datasource.CreateMonitor(monitor)
}

func (l Tract) GetMonitorByID(id string) (*tract.BalanceMonitor, error) {
	return l.datasource.GetMonitorByID(id)
}

func (l Tract) GetAllMonitors() ([]tract.BalanceMonitor, error) {
	return l.datasource.GetAllMonitors()
}

func (l Tract) UpdateMonitor(monitor *tract.BalanceMonitor) error {
	return l.datasource.UpdateMonitor(monitor)
}

func (l Tract) DeleteMonitor(id string) error {
	return l.datasource.DeleteMonitor(id)
}
