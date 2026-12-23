package scheduling

import (
	"fmt"
	"time"

	"seve/internal/platform"
)

// TimeBlock keeps new bookings out of a period.
type TimeBlock struct {
	id             platform.TimeBlockID
	businessID     platform.BusinessID
	kind           string
	professionalID platform.ProfessionalID
	locationID     platform.LocationID
	starts         time.Time
	ends           time.Time
}

// NewTimeBlock checks kind, ids, and that the start is before the end.
func NewTimeBlock(id platform.TimeBlockID, business platform.BusinessID, kind string, professional platform.ProfessionalID, location platform.LocationID, starts, ends time.Time) (TimeBlock, error) {
	if !starts.Before(ends) || business.IsZero() || id.IsZero() {
		return TimeBlock{}, fmt.Errorf("block range: %w", ErrInvalid)
	}
	switch kind {
	case "professional":
		if professional.IsZero() || !location.IsZero() {
			return TimeBlock{}, fmt.Errorf("professional block: %w", ErrInvalid)
		}
	case "location":
		if location.IsZero() || !professional.IsZero() {
			return TimeBlock{}, fmt.Errorf("location block: %w", ErrInvalid)
		}
	default:
		return TimeBlock{}, fmt.Errorf("block kind: %w", ErrInvalid)
	}
	return TimeBlock{
		id: id, businessID: business, kind: kind, professionalID: professional, locationID: location,
		starts: starts, ends: ends,
	}, nil
}

// LoadTimeBlock rebuilds a stored block.
func LoadTimeBlock(id platform.TimeBlockID, business platform.BusinessID, kind string, professional platform.ProfessionalID, location platform.LocationID, starts, ends time.Time) TimeBlock {
	return TimeBlock{id: id, businessID: business, kind: kind, professionalID: professional, locationID: location, starts: starts, ends: ends}
}

func (b TimeBlock) ID() platform.TimeBlockID                { return b.id }
func (b TimeBlock) BusinessID() platform.BusinessID         { return b.businessID }
func (b TimeBlock) Kind() string                            { return b.kind }
func (b TimeBlock) ProfessionalID() platform.ProfessionalID { return b.professionalID }
func (b TimeBlock) LocationID() platform.LocationID         { return b.locationID }
func (b TimeBlock) Starts() time.Time                       { return b.starts }
func (b TimeBlock) Ends() time.Time                         { return b.ends }

func (b TimeBlock) blocks(professional platform.ProfessionalID, location platform.LocationID, start, end time.Time) bool {
	if !overlaps(b.starts, b.ends, start, end) {
		return false
	}
	if b.kind == "professional" && b.professionalID == professional {
		return true
	}
	return b.kind == "location" && b.locationID == location
}
