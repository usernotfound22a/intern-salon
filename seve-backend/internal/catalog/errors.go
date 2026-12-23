package catalog

import "errors"

var (
	// ErrBusinessExists means the owner already has a business.
	ErrBusinessExists = errors.New("this account already has a business")
	// ErrCurrencyFixed means currency was sent on an update.
	ErrCurrencyFixed = errors.New("currency cannot be changed")
	// ErrInvalid means a field failed a format rule.
	ErrInvalid = errors.New("check the highlighted fields and try again")
	// ErrNotFound means the row is missing or belongs to someone else.
	ErrNotFound = errors.New("not found")
	// ErrUnauthenticated means the session is missing.
	ErrUnauthenticated = errors.New("sign in to continue")
)
