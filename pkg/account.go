package pkg

import (
	"fmt"

	"github.com/miguellzzz72-source/tract/config"

	"github.com/miguellzzz72-source/tract"
)

// CreateAccount creates a new account in the database.
func (l Tract) CreateAccount(account tract.Account) (tract.Account, error) {
	if account.Name == "" {
		identity, err := l.GetIdentity(account.IdentityID)
		if err != nil {
			return tract.Account{}, err
		}
		if identity.IdentityType == "organization" {
			account.Name = identity.OrganizationName
		} else {
			account.Name = fmt.Sprintf("%s %s", identity.FirstName, identity.LastName)
		}
	}

	if account.Number == "" {
		cnf, err := config.Fetch()
		if err != nil {
			return tract.Account{}, err
		}
		if cnf.AccountNumberGeneration.HttpService.Url != "" {

		}
	}
	return l.datasource.CreateAccount(account)
}

// GetAccount retrieves an account from the database by ID.
func (l Tract) GetAccount(id string) (*tract.Account, error) {
	return l.datasource.GetAccountByID(id)
}

// GetAccountByNumber retrieves an account from the database by ID.
func (l Tract) GetAccountByNumber(id string) (*tract.Account, error) {
	return l.datasource.GetAccountByNumber(id)
}

// GetAllAccounts retrieves all accounts from the database.
func (l Tract) GetAllAccounts() ([]tract.Account, error) {
	return l.datasource.GetAllAccounts()
}

// UpdateAccount updates an account in the database.
func (l Tract) UpdateAccount(account *tract.Account) error {
	return l.datasource.UpdateAccount(account)
}

// DeleteAccount deletes an account from the database by ID.
func (l Tract) DeleteAccount(id string) error {
	return l.datasource.DeleteAccount(id)
}
