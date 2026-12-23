package platform

import "time"

// Clock is the time source domain code uses when a test needs a fixed value.
type Clock interface {
	Now() time.Time
}

// SystemClock reads the current UTC time.
type SystemClock struct{}

// Now returns the current UTC time.
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}

// FixedClock returns one instant.
type FixedClock struct {
	At time.Time
}

// Now returns At.
func (c FixedClock) Now() time.Time {
	return c.At
}
