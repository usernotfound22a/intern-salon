package scheduling

import "errors"

var (
	// ErrNotBookable means the business or location is not accepting bookings.
	ErrNotBookable = errors.New("this location is not accepting bookings")
	// ErrTimeTaken means the professional is already booked then.
	ErrTimeTaken = errors.New("that time was just taken")
	// ErrProfessionalUnavailable means the professional cannot take that start.
	ErrProfessionalUnavailable = errors.New("that professional is not available then")
	// ErrNotFound means the row is missing or outside the caller's scope.
	ErrNotFound = errors.New("not found")
	// ErrNoticePassed means the client can no longer move the visit.
	ErrNoticePassed = errors.New("the business has to make this change")
	// ErrStatusFinal means the visit can no longer change.
	ErrStatusFinal = errors.New("this visit can no longer be changed")
	// ErrLocationMismatch means a client tried to change location.
	ErrLocationMismatch = errors.New("a client cannot move a visit to another location")
	// ErrNotStarted means completion was attempted before the start.
	ErrNotStarted = errors.New("this visit has not started yet")
	// ErrInvalid means the request failed a format rule.
	ErrInvalid = errors.New("check the highlighted fields and try again")
	// ErrUnauthenticated means the session is missing.
	ErrUnauthenticated = errors.New("sign in to continue")
	// ErrTimeOpen means the requested start can still be confirmed.
	ErrTimeOpen = errors.New("that time is open")
	// ErrAlreadyBooked means the only visit in the way is the caller's.
	ErrAlreadyBooked = errors.New("that time is on a visit you already have")
	// ErrWaitLimit means the client already has 10 active waits.
	ErrWaitLimit = errors.New("you already have 10 waits")
)

const (
	statusBooked      = "booked"
	statusOnTime      = "cancelled_on_time"
	statusLate        = "late_cancellation"
	statusByBusiness  = "cancelled_by_business"
	statusCompleted   = "completed"
	statusNoShow      = "no_show"
	statusActive      = "active"
	statusWaitLeft    = "left"
	statusWaitExpired = "expired"
	statusWaitClosed  = "closed"
)
