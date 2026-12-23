package scheduling

import (
	"strconv"
	"strings"
	"time"

	"seve/internal/platform"
)

func overlaps(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}

func weekdayName(t time.Time) string {
	return strings.ToLower(t.Weekday().String())
}

func clockMinutes(value string) (int, bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, errH := strconv.Atoi(parts[0])
	min, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil {
		return 0, false
	}
	return hour*60 + min, true
}

func hoursFor(hours []Hour, day time.Time) (openMin, closeMin int, ok bool) {
	name := weekdayName(day)
	for _, hour := range hours {
		if hour.Weekday != name {
			continue
		}
		openMin, ok1 := clockMinutes(hour.Opens)
		closeMin, ok2 := clockMinutes(hour.Closes)
		return openMin, closeMin, ok1 && ok2 && openMin < closeMin
	}
	return 0, 0, false
}

func onGrid(t time.Time) bool {
	return t.Second() == 0 && t.Nanosecond() == 0 && t.Minute()%15 == 0
}

func civilDate(t time.Time, loc *time.Location) time.Time {
	local := t.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

func withinHorizon(start, now time.Time, loc *time.Location) bool {
	last := civilDate(now, loc).AddDate(0, 0, 90)
	return !civilDate(start, loc).After(last)
}

func assignmentHours(person ProfessionalView, location platform.LocationID) []Hour {
	for _, assignment := range person.Assignments {
		if assignment.LocationID == location {
			return assignment.Hours
		}
	}
	return nil
}

func performs(person ProfessionalView, service platform.ServiceID) bool {
	for _, id := range person.ServiceIDs {
		if id == service {
			return true
		}
	}
	return false
}

func eligible(person ProfessionalView, location platform.LocationID, service platform.ServiceID) bool {
	return eligibleAll(person, location, []platform.ServiceID{service})
}

func eligibleAll(person ProfessionalView, location platform.LocationID, services []platform.ServiceID) bool {
	if person.State != "active" || assignmentHours(person, location) == nil || len(services) == 0 {
		return false
	}
	seen := map[platform.ServiceID]bool{}
	for _, id := range services {
		if seen[id] {
			continue
		}
		seen[id] = true
		if !performs(person, id) {
			return false
		}
	}
	return true
}
