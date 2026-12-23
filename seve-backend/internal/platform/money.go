package platform

import (
	"fmt"
	"unicode"
)

// Money is a non-negative minor-unit amount and an ISO 4217 currency code.
type Money struct {
	minor    int64
	currency string
}

// NewMoney rejects a negative amount or a currency that is not three letters.
func NewMoney(minor int64, currency string) (Money, error) {
	if minor < 0 {
		return Money{}, fmt.Errorf("money: amount must be zero or greater")
	}
	if len(currency) != 3 {
		return Money{}, fmt.Errorf("money: currency must be three letters")
	}
	for _, r := range currency {
		if !unicode.IsLetter(r) || unicode.IsLower(r) {
			return Money{}, fmt.Errorf("money: currency must be three letters")
		}
	}
	return Money{minor: minor, currency: currency}, nil
}

// Minor returns the minor-unit amount.
func (m Money) Minor() int64 { return m.minor }

// Currency returns the ISO 4217 code.
func (m Money) Currency() string { return m.currency }
