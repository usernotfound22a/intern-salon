package catalog

import (
	"strings"

	"seve/internal/platform"
)

// Business is the brand a client books with.
type Business struct {
	id              platform.BusinessID
	ownerID         platform.AccountID
	name            string
	description     string
	contactEmail    string
	currency        string
	accepting       bool
	cancellationMin int
	minimumMin      int
}

// NewBusiness creates a business with default notices and accepting bookings.
func NewBusiness(id platform.BusinessID, owner platform.AccountID, name, description, contactEmail, currency string) (Business, error) {
	name = strings.TrimSpace(name)
	contactEmail = strings.TrimSpace(contactEmail)
	if name == "" || !strings.Contains(contactEmail, "@") {
		return Business{}, ErrInvalid
	}
	money, err := platform.NewMoney(0, currency)
	if err != nil {
		return Business{}, ErrInvalid
	}
	return Business{
		id:              id,
		ownerID:         owner,
		name:            name,
		description:     strings.TrimSpace(description),
		contactEmail:    contactEmail,
		currency:        money.Currency(),
		accepting:       true,
		cancellationMin: 1440,
		minimumMin:      15,
	}, nil
}

// LoadBusiness rebuilds a stored business.
func LoadBusiness(id platform.BusinessID, owner platform.AccountID, name, description, contactEmail, currency string, accepting bool, cancellation, minimum int) Business {
	return Business{
		id: id, ownerID: owner, name: name, description: description, contactEmail: contactEmail,
		currency: currency, accepting: accepting, cancellationMin: cancellation, minimumMin: minimum,
	}
}

func (b Business) ID() platform.BusinessID     { return b.id }
func (b Business) OwnerID() platform.AccountID { return b.ownerID }
func (b Business) Name() string                { return b.name }
func (b Business) Description() string         { return b.description }
func (b Business) ContactEmail() string        { return b.contactEmail }
func (b Business) Currency() string            { return b.currency }
func (b Business) Accepting() bool             { return b.accepting }
func (b Business) CancellationNotice() int     { return b.cancellationMin }
func (b Business) MinimumNotice() int          { return b.minimumMin }

// Update applies profile and notice changes. Currency is never changed here.
func (b Business) Update(name, description, contactEmail *string, accepting *bool, cancellation, minimum *int) (Business, error) {
	if name != nil {
		if strings.TrimSpace(*name) == "" {
			return Business{}, ErrInvalid
		}
		b.name = strings.TrimSpace(*name)
	}
	if description != nil {
		b.description = strings.TrimSpace(*description)
	}
	if contactEmail != nil {
		if !strings.Contains(*contactEmail, "@") {
			return Business{}, ErrInvalid
		}
		b.contactEmail = strings.TrimSpace(*contactEmail)
	}
	if accepting != nil {
		b.accepting = *accepting
	}
	if cancellation != nil {
		if *cancellation < 0 || *cancellation > 43200 {
			return Business{}, ErrInvalid
		}
		b.cancellationMin = *cancellation
	}
	if minimum != nil {
		if *minimum < 0 || *minimum > 10080 {
			return Business{}, ErrInvalid
		}
		b.minimumMin = *minimum
	}
	return b, nil
}
