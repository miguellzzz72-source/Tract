package tract

import "github.com/miguellzzz72-source/tract/model"

func (l *Tract) CreateIdentity(identity model.Identity) (model.Identity, error) {
	return l.datasource.CreateIdentity(identity)
}

func (l *Tract) GetIdentity(id string) (*model.Identity, error) {
	return l.datasource.GetIdentityByID(id)
}

func (l *Tract) GetAllIdentities() ([]model.Identity, error) {
	return l.datasource.GetAllIdentities()
}

func (l *Tract) UpdateIdentity(identity *model.Identity) error {
	return l.datasource.UpdateIdentity(identity)
}

func (l *Tract) DeleteIdentity(id string) error {
	return l.datasource.DeleteIdentity(id)
}
