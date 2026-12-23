package catalog

// AcceptsNewBookings reports whether any location is active. The business accepting flag is separate.
func AcceptsNewBookings(locations []Location) bool {
	for _, location := range locations {
		if location.State() == "active" {
			return true
		}
	}
	return false
}

// Offered reports whether a service can be booked at a location.
func Offered(item MenuItem, location Location, people []Professional) bool {
	if item.State() != "active" || location.State() != "active" {
		return false
	}
	for _, person := range people {
		if person.State() != "active" || !person.Performs(item.ID()) {
			continue
		}
		for _, assignment := range person.Assignments() {
			if assignment.LocationID == location.ID() && hoursCanFit(location.Hours(), assignment.Hours, item.Duration()) {
				return true
			}
		}
	}
	return false
}

func hoursCanFit(locationHours, professionalHours []Hour, duration int) bool {
	for _, loc := range locationHours {
		for _, pro := range professionalHours {
			if loc.Weekday != pro.Weekday {
				continue
			}
			open, err1 := clockMinutes(loc.Opens)
			closeLoc, err2 := clockMinutes(loc.Closes)
			openPro, err3 := clockMinutes(pro.Opens)
			closePro, err4 := clockMinutes(pro.Closes)
			if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
				continue
			}
			start := open
			if openPro > start {
				start = openPro
			}
			end := closeLoc
			if closePro < end {
				end = closePro
			}
			if end-start >= duration {
				return true
			}
		}
	}
	return false
}
