package platform

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

// Generator creates 16-byte identifiers.
type Generator interface {
	New() ([16]byte, error)
}

// RandomGenerator reads cryptographic random bytes and sets UUID version bits.
type RandomGenerator struct{}

// New returns a version-4 identifier.
func (RandomGenerator) New() ([16]byte, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return b, fmt.Errorf("generate id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return b, nil
}

func formatUUID(id [16]byte) string {
	var buf [36]byte
	hex.Encode(buf[0:8], id[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], id[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], id[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], id[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], id[10:16])
	return string(buf[:])
}

func parseUUID(s string) ([16]byte, error) {
	var id [16]byte
	clean := strings.ReplaceAll(strings.TrimSpace(s), "-", "")
	if len(clean) != 32 {
		return id, fmt.Errorf("parse id: invalid length")
	}
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != 16 {
		return id, fmt.Errorf("parse id: %w", err)
	}
	copy(id[:], raw)
	return id, nil
}

// AccountID identifies an account.
type AccountID [16]byte

// NewAccountID generates an account id.
func NewAccountID(g Generator) (AccountID, error) {
	b, err := g.New()
	if err != nil {
		return AccountID{}, err
	}
	return AccountID(b), nil
}

// ParseAccountID parses a canonical UUID string.
func ParseAccountID(s string) (AccountID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return AccountID{}, err
	}
	return AccountID(b), nil
}

func (id AccountID) String() string { return formatUUID([16]byte(id)) }
func (id AccountID) IsZero() bool   { return id == AccountID{} }

// BusinessID identifies a business.
type BusinessID [16]byte

// NewBusinessID generates a business id.
func NewBusinessID(g Generator) (BusinessID, error) {
	b, err := g.New()
	if err != nil {
		return BusinessID{}, err
	}
	return BusinessID(b), nil
}

// ParseBusinessID parses a canonical UUID string.
func ParseBusinessID(s string) (BusinessID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return BusinessID{}, err
	}
	return BusinessID(b), nil
}

func (id BusinessID) String() string { return formatUUID([16]byte(id)) }
func (id BusinessID) IsZero() bool   { return id == BusinessID{} }

// LocationID identifies a location.
type LocationID [16]byte

// NewLocationID generates a location id.
func NewLocationID(g Generator) (LocationID, error) {
	b, err := g.New()
	if err != nil {
		return LocationID{}, err
	}
	return LocationID(b), nil
}

// ParseLocationID parses a canonical UUID string.
func ParseLocationID(s string) (LocationID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return LocationID{}, err
	}
	return LocationID(b), nil
}

func (id LocationID) String() string { return formatUUID([16]byte(id)) }
func (id LocationID) IsZero() bool   { return id == LocationID{} }

// ServiceID identifies a menu item.
type ServiceID [16]byte

// NewServiceID generates a service id.
func NewServiceID(g Generator) (ServiceID, error) {
	b, err := g.New()
	if err != nil {
		return ServiceID{}, err
	}
	return ServiceID(b), nil
}

// ParseServiceID parses a canonical UUID string.
func ParseServiceID(s string) (ServiceID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return ServiceID{}, err
	}
	return ServiceID(b), nil
}

func (id ServiceID) String() string { return formatUUID([16]byte(id)) }
func (id ServiceID) IsZero() bool   { return id == ServiceID{} }

// ProfessionalID identifies a professional.
type ProfessionalID [16]byte

// NewProfessionalID generates a professional id.
func NewProfessionalID(g Generator) (ProfessionalID, error) {
	b, err := g.New()
	if err != nil {
		return ProfessionalID{}, err
	}
	return ProfessionalID(b), nil
}

// ParseProfessionalID parses a canonical UUID string.
func ParseProfessionalID(s string) (ProfessionalID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return ProfessionalID{}, err
	}
	return ProfessionalID(b), nil
}

func (id ProfessionalID) String() string { return formatUUID([16]byte(id)) }
func (id ProfessionalID) IsZero() bool   { return id == ProfessionalID{} }

// LessProfessional reports whether a sorts before b.
func LessProfessional(a, b ProfessionalID) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// AppointmentID identifies an appointment.
type AppointmentID [16]byte

// NewAppointmentID generates an appointment id.
func NewAppointmentID(g Generator) (AppointmentID, error) {
	b, err := g.New()
	if err != nil {
		return AppointmentID{}, err
	}
	return AppointmentID(b), nil
}

// ParseAppointmentID parses a canonical UUID string.
func ParseAppointmentID(s string) (AppointmentID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return AppointmentID{}, err
	}
	return AppointmentID(b), nil
}

func (id AppointmentID) String() string { return formatUUID([16]byte(id)) }
func (id AppointmentID) IsZero() bool   { return id == AppointmentID{} }

// WaitID identifies a request to be told when a time opens.
type WaitID [16]byte

// NewWaitID generates a wait id.
func NewWaitID(g Generator) (WaitID, error) {
	b, err := g.New()
	if err != nil {
		return WaitID{}, err
	}
	return WaitID(b), nil
}

// ParseWaitID parses a canonical UUID string.
func ParseWaitID(s string) (WaitID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return WaitID{}, err
	}
	return WaitID(b), nil
}

func (id WaitID) String() string { return formatUUID([16]byte(id)) }
func (id WaitID) IsZero() bool   { return id == WaitID{} }

// TimeBlockID identifies a time block.
type TimeBlockID [16]byte

// NewTimeBlockID generates a time block id.
func NewTimeBlockID(g Generator) (TimeBlockID, error) {
	b, err := g.New()
	if err != nil {
		return TimeBlockID{}, err
	}
	return TimeBlockID(b), nil
}

// ParseTimeBlockID parses a canonical UUID string.
func ParseTimeBlockID(s string) (TimeBlockID, error) {
	b, err := parseUUID(s)
	if err != nil {
		return TimeBlockID{}, err
	}
	return TimeBlockID(b), nil
}

func (id TimeBlockID) String() string { return formatUUID([16]byte(id)) }
func (id TimeBlockID) IsZero() bool   { return id == TimeBlockID{} }

// MailID identifies an outbound mail row.
type MailID [16]byte

// NewMailID generates a mail id.
func NewMailID(g Generator) (MailID, error) {
	b, err := g.New()
	if err != nil {
		return MailID{}, err
	}
	return MailID(b), nil
}

func (id MailID) String() string { return formatUUID([16]byte(id)) }
func (id MailID) IsZero() bool   { return id == MailID{} }
