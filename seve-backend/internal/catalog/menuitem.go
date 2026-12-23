package catalog

import (
	"strings"

	"seve/internal/platform"
)

// MenuItem is the Go type for the spec's Service, so the use-case type can stay Service.
type MenuItem struct {
	id          platform.ServiceID
	businessID  platform.BusinessID
	name        string
	description string
	duration    int
	priceMinor  int64
	currency    string
	state       string
}

// NewMenuItem creates an active service.
func NewMenuItem(id platform.ServiceID, businessID platform.BusinessID, name, description, currency string, duration int, price int64) (MenuItem, error) {
	name = strings.TrimSpace(name)
	if name == "" || duration < 5 || duration > 480 {
		return MenuItem{}, ErrInvalid
	}
	money, err := platform.NewMoney(price, currency)
	if err != nil {
		return MenuItem{}, ErrInvalid
	}
	return MenuItem{
		id: id, businessID: businessID, name: name, description: strings.TrimSpace(description),
		duration: duration, priceMinor: money.Minor(), currency: money.Currency(), state: "active",
	}, nil
}

// LoadMenuItem rebuilds a stored service.
func LoadMenuItem(id platform.ServiceID, businessID platform.BusinessID, name, description, currency, state string, duration int, price int64) MenuItem {
	return MenuItem{
		id: id, businessID: businessID, name: name, description: description,
		duration: duration, priceMinor: price, currency: currency, state: state,
	}
}

func (m MenuItem) ID() platform.ServiceID          { return m.id }
func (m MenuItem) BusinessID() platform.BusinessID { return m.businessID }
func (m MenuItem) Name() string                    { return m.name }
func (m MenuItem) Description() string             { return m.description }
func (m MenuItem) Duration() int                   { return m.duration }
func (m MenuItem) PriceMinor() int64               { return m.priceMinor }
func (m MenuItem) Currency() string                { return m.currency }
func (m MenuItem) State() string                   { return m.state }

// Update edits the menu item. An empty state keeps the current one.
func (m MenuItem) Update(name, description string, duration int, price int64, state string) (MenuItem, error) {
	next, err := NewMenuItem(m.id, m.businessID, name, description, m.currency, duration, price)
	if err != nil {
		return MenuItem{}, err
	}
	if state == "" {
		state = m.state
	}
	if state != "active" && state != "withdrawn" {
		return MenuItem{}, ErrInvalid
	}
	next.state = state
	return next, nil
}
