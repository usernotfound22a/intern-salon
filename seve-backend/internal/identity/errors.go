package identity

import "errors"

var (
	// ErrEmailTaken means the email already belongs to an account.
	ErrEmailTaken = errors.New("email is already registered")
	// ErrInvalidCredentials means the email or password does not match an open account.
	ErrInvalidCredentials = errors.New("email or password is incorrect")
	// ErrUnauthenticated means the session is missing or expired.
	ErrUnauthenticated = errors.New("sign in to continue")
	// ErrResetInvalid means the reset token cannot be used.
	ErrResetInvalid = errors.New("that reset link is no longer valid")
	// ErrInvalid means a field failed a format rule.
	ErrInvalid = errors.New("check the highlighted fields and try again")
	// ErrNotFound means the row is missing.
	ErrNotFound = errors.New("not found")
)
