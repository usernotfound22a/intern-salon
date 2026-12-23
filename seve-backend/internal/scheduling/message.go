package scheduling

import (
	"fmt"
	"strings"
	"time"
)

const openingSubject = "A time you asked for is open"

// openingBody tells one waiting client that a start can be confirmed.
func openingBody(location string, services []ServiceView, currency, professional string, any bool, start, end time.Time) string {
	var b strings.Builder
	b.WriteString("A time you asked for is open. It is not reserved. Confirm it to keep it.\n")
	b.WriteString("Location: " + location + "\n")
	for _, service := range services {
		fmt.Fprintf(&b, "Service: %s\nDuration: %d minutes\nPrice: %d %s\n", service.Name, service.Duration, service.PriceMinor, currency)
	}
	if any {
		b.WriteString("Professional: A professional who performs every selected service\n")
	} else {
		b.WriteString("Professional: " + professional + "\n")
	}
	fmt.Fprintf(&b, "Start: %s\nEnd: %s", start.Format(time.RFC3339), end.Format(time.RFC3339))
	return b.String()
}

// serviceLines names every copied service, one Service label per line.
func serviceLines(appt Appointment) string {
	lines := appt.Lines()
	parts := make([]string, len(lines))
	for i, line := range lines {
		parts[i] = "Service: " + line.Name()
	}
	return strings.Join(parts, "\n")
}
