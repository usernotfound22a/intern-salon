package identity

import (
	"strings"
	"time"

	"seve/internal/platform"
)

// Account is a person who can sign in.
type Account struct {
	id           platform.AccountID
	name         string
	email        string
	phone        string
	passwordHash string
	closedAt     time.Time
	closed       bool
}

// NewAccount requires a name and email. The password hash is stored as given.
func NewAccount(id platform.AccountID, name, email, phone, passwordHash string) (Account, error) {
	name = strings.TrimSpace(name)
	email = normalizeEmail(email)
	if name == "" || email == "" || passwordHash == "" {
		return Account{}, ErrInvalid
	}
	return Account{
		id:           id,
		name:         name,
		email:        email,
		phone:        strings.TrimSpace(phone),
		passwordHash: passwordHash,
	}, nil
}

// LoadAccount rebuilds a stored account without repeating create-time checks.
func LoadAccount(id platform.AccountID, name, email, phone, passwordHash string, closedAt time.Time, closed bool) Account {
	return Account{
		id:           id,
		name:         name,
		email:        email,
		phone:        phone,
		passwordHash: passwordHash,
		closedAt:     closedAt,
		closed:       closed,
	}
}

// ID returns the account id.
func (a Account) ID() platform.AccountID { return a.id }

// Name returns the display name.
func (a Account) Name() string { return a.name }

// Email returns the stored email.
func (a Account) Email() string { return a.email }

// Phone returns the optional phone.
func (a Account) Phone() string { return a.phone }

// PasswordHash returns the bcrypt hash.
func (a Account) PasswordHash() string { return a.passwordHash }

// Closed reports whether the account can sign in.
func (a Account) Closed() bool { return a.closed }

// ClosedAt returns the closure time.
func (a Account) ClosedAt() time.Time { return a.closedAt }

// WithProfile returns a copy with a new name and phone.
func (a Account) WithProfile(name, phone string) (Account, error) {
	name = strings.TrimSpace(name)
	if !a.closed && name == "" {
		return Account{}, ErrInvalid
	}
	a.name = name
	a.phone = strings.TrimSpace(phone)
	return a, nil
}

// WithPassword returns a copy with a new hash.
func (a Account) WithPassword(hash string) Account {
	a.passwordHash = hash
	return a
}

// Close returns a closed copy with contact details removed.
func (a Account) Close(at time.Time, tombstone string) Account {
	a.closed = true
	a.closedAt = at
	a.name = ""
	a.phone = ""
	a.email = tombstone
	return a
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
