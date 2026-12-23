package catalog

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var weekdays = map[string]struct{}{
	"monday": {}, "tuesday": {}, "wednesday": {}, "thursday": {},
	"friday": {}, "saturday": {}, "sunday": {},
}

// Hour is one continuous weekday range.
type Hour struct {
	Weekday string
	Opens   string
	Closes  string
}

func validateHours(hours []Hour) error {
	seen := map[string]struct{}{}
	for _, hour := range hours {
		if _, ok := weekdays[hour.Weekday]; !ok {
			return fmt.Errorf("weekday: %w", ErrInvalid)
		}
		if _, ok := seen[hour.Weekday]; ok {
			return fmt.Errorf("duplicate weekday: %w", ErrInvalid)
		}
		seen[hour.Weekday] = struct{}{}
		open, err := clockMinutes(hour.Opens)
		if err != nil {
			return err
		}
		closeMin, err := clockMinutes(hour.Closes)
		if err != nil {
			return err
		}
		if open >= closeMin {
			return fmt.Errorf("hours order: %w", ErrInvalid)
		}
	}
	return nil
}

func clockMinutes(value string) (int, error) {
	parts := strings.Split(value, ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("clock: %w", ErrInvalid)
	}
	hour, errH := strconv.Atoi(parts[0])
	min, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || hour > 23 || min > 59 || min%15 != 0 {
		return 0, fmt.Errorf("clock grid: %w", ErrInvalid)
	}
	return hour*60 + min, nil
}

func validZone(name string) error {
	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("time zone: %w", ErrInvalid)
	}
	return nil
}

func copyHours(hours []Hour) []Hour {
	out := make([]Hour, len(hours))
	copy(out, hours)
	return out
}
