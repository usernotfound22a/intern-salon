package discovery

// Hour is one weekday range.
type Hour struct {
	Weekday string
	Opens   string
	Closes  string
}

// Location is the public location record.
type Location struct {
	ID         string
	BusinessID string
	Name       string
	Address    string
	City       string
	TimeZone   string
	Phone      string
	State      string
	Hours      []Hour
}

// MenuItem is one menu item at the business. The JSON name remains service.
type MenuItem struct {
	ID          string
	BusinessID  string
	Name        string
	Description string
	Duration    int
	PriceMinor  int64
	Currency    string
	State       string
}

// Assignment is a professional's hours at one location.
type Assignment struct {
	LocationID string
	Hours      []Hour
}

// Professional is a person who may be offered at a location.
type Professional struct {
	ID          string
	Name        string
	State       string
	ServiceIDs  []string
	Assignments []Assignment
}

// Snapshot is one location plus the menu and staff used to decide if it is bookable.
type Snapshot struct {
	BusinessName  string
	Description   string
	Accepting     bool
	Location      Location
	Services      []MenuItem
	Professionals []Professional
}

// Hit is one search result.
type Hit struct {
	LocationID   string
	BusinessID   string
	BusinessName string
	LocationName string
	City         string
	Address      string
}

// PublicProfessional is the only professional data a public profile returns.
type PublicProfessional struct {
	ID   string
	Name string
}

// Profile is the public page for one bookable location.
type Profile struct {
	BusinessName  string
	Description   string
	Location      Location
	Services      []MenuItem
	Professionals []PublicProfessional
}
