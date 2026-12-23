package discovery

import "errors"

var (
	// ErrInvalid means the search has no words.
	ErrInvalid = errors.New("check the highlighted fields and try again")
	// ErrNotFound means the location is missing or not bookable.
	ErrNotFound = errors.New("not found")
)
