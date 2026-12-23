package scheduling

import (
	"context"
	"time"

	"seve/internal/platform"
)

// Hour is one weekday range in HH:MM.
type Hour struct {
	Weekday string
	Opens   string
	Closes  string
}

// BusinessView is the catalog data scheduling needs.
type BusinessView struct {
	ID           platform.BusinessID
	OwnerID      platform.AccountID
	Name         string
	Accepting    bool
	Cancellation int
	Minimum      int
	Currency     string
}

// LocationView is one location and its opening hours.
type LocationView struct {
	ID         platform.LocationID
	BusinessID platform.BusinessID
	Name       string
	Address    string
	City       string
	TimeZone   string
	Phone      string
	State      string
	Hours      []Hour
}

// ServiceView is one menu item snapshot.
type ServiceView struct {
	ID         platform.ServiceID
	BusinessID platform.BusinessID
	Name       string
	Duration   int
	PriceMinor int64
	Currency   string
	State      string
}

// AssignmentView is one professional location assignment.
type AssignmentView struct {
	LocationID platform.LocationID
	Hours      []Hour
}

// ProfessionalView is a person who can be booked.
type ProfessionalView struct {
	ID          platform.ProfessionalID
	BusinessID  platform.BusinessID
	Name        string
	Email       string
	State       string
	ServiceIDs  []platform.ServiceID
	Assignments []AssignmentView
}

// CatalogReader is the catalog data scheduling is allowed to read.
type CatalogReader interface {
	Business(ctx context.Context, id platform.BusinessID) (BusinessView, error)
	BusinessByOwner(ctx context.Context, owner platform.AccountID) (BusinessView, error)
	Location(ctx context.Context, id platform.LocationID) (LocationView, error)
	Service(ctx context.Context, id platform.ServiceID) (ServiceView, error)
	Professionals(ctx context.Context, businessID platform.BusinessID) ([]ProfessionalView, error)
	ProfessionalsByEmail(ctx context.Context, email string) ([]ProfessionalView, error)
}

// Slot is one offered start.
type Slot struct {
	Start            time.Time
	End              time.Time
	ProfessionalID   platform.ProfessionalID
	ProfessionalName string
}

// Record is an appointment plus the names shown to callers.
type Record struct {
	Appointment      Appointment
	LocationName     string
	ProfessionalName string
	ClientName       string
	ClientEmail      string
	ClientPhone      string
	ClientClosed     bool
}

// Mail is queued in the same transaction as the visit change.
type Mail struct {
	ID        platform.MailID
	To        string
	Subject   string
	Body      string
	CreatedAt time.Time
}

// Client is one person who has booked at a business.
type Client struct {
	AccountID platform.AccountID
	Name      string
	Email     string
	Phone     string
	Closed    bool
}
