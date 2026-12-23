package discovery

import (
	"context"
	"sort"
	"strconv"
	"strings"
)

// SearchStore reads catalog rows for search. Discovery does not import the catalog package.
type SearchStore interface {
	All(ctx context.Context) ([]Snapshot, error)
	One(ctx context.Context, locationID string) (Snapshot, error)
}

// Service owns search and public profile reads.
type Service struct {
	store SearchStore
}

// NewService wires discovery reads.
func NewService(store SearchStore) *Service {
	return &Service{store: store}
}

// Search returns bookable locations matching business name, service name, or city.
func (s *Service) Search(ctx context.Context, q, city string) ([]Hit, error) {
	q = strings.TrimSpace(q)
	city = strings.TrimSpace(city)
	if q == "" && city == "" {
		return nil, ErrInvalid
	}
	rows, err := s.store.All(ctx)
	if err != nil {
		return nil, err
	}
	hits := []Hit{}
	for _, snap := range rows {
		offer, ok := bookable(snap)
		if !ok || !matches(snap, offer, q, city) {
			continue
		}
		hits = append(hits, Hit{
			LocationID: snap.Location.ID, BusinessID: snap.Location.BusinessID,
			BusinessName: snap.BusinessName, LocationName: snap.Location.Name,
			City: snap.Location.City, Address: snap.Location.Address,
		})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].LocationID < hits[j].LocationID })
	return hits, nil
}

// Profile returns one bookable location. A paused, retired, or not-yet-bookable location is not found.
func (s *Service) Profile(ctx context.Context, locationID string) (Profile, error) {
	snap, err := s.store.One(ctx, locationID)
	if err != nil {
		return Profile{}, err
	}
	offer, ok := bookable(snap)
	if !ok {
		return Profile{}, ErrNotFound
	}
	people := make([]PublicProfessional, len(offer.professionals))
	for i, person := range offer.professionals {
		people[i] = PublicProfessional{ID: person.ID, Name: person.Name}
	}
	sort.Slice(people, func(i, j int) bool { return people[i].ID < people[j].ID })
	return Profile{
		BusinessName: snap.BusinessName, Description: snap.Description,
		Location: snap.Location, Services: offer.services, Professionals: people,
	}, nil
}

type offer struct {
	services      []MenuItem
	professionals []Professional
}

func bookable(snap Snapshot) (offer, bool) {
	if !snap.Accepting || snap.Location.State != "active" {
		return offer{}, false
	}
	var result offer
	seen := map[string]struct{}{}
	for _, item := range snap.Services {
		if item.State != "active" {
			continue
		}
		var fits []Professional
		for _, person := range snap.Professionals {
			if person.State != "active" || !contains(person.ServiceIDs, item.ID) {
				continue
			}
			for _, assignment := range person.Assignments {
				if assignment.LocationID == snap.Location.ID && hoursFit(snap.Location.Hours, assignment.Hours, item.Duration) {
					fits = append(fits, person)
					break
				}
			}
		}
		if len(fits) == 0 {
			continue
		}
		result.services = append(result.services, item)
		for _, person := range fits {
			if _, ok := seen[person.ID]; ok {
				continue
			}
			seen[person.ID] = struct{}{}
			result.professionals = append(result.professionals, person)
		}
	}
	if len(result.services) == 0 {
		return offer{}, false
	}
	return result, true
}

func matches(snap Snapshot, row offer, q, city string) bool {
	if q != "" && !everyWord(q, func(word string) bool {
		if containsFold(snap.BusinessName, word) {
			return true
		}
		for _, item := range row.services {
			if containsFold(item.Name, word) {
				return true
			}
		}
		return false
	}) {
		return false
	}
	if city != "" && !everyWord(city, func(word string) bool {
		return containsFold(snap.Location.City, word)
	}) {
		return false
	}
	return true
}

func everyWord(value string, match func(string) bool) bool {
	words := strings.Fields(value)
	if len(words) == 0 {
		return false
	}
	for _, word := range words {
		if !match(word) {
			return false
		}
	}
	return true
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

func contains(ids []string, id string) bool {
	for _, candidate := range ids {
		if candidate == id {
			return true
		}
	}
	return false
}

func hoursFit(locationHours, professionalHours []Hour, duration int) bool {
	for _, loc := range locationHours {
		for _, pro := range professionalHours {
			if loc.Weekday != pro.Weekday {
				continue
			}
			open, ok1 := clockMinutes(loc.Opens)
			closeLoc, ok2 := clockMinutes(loc.Closes)
			openPro, ok3 := clockMinutes(pro.Opens)
			closePro, ok4 := clockMinutes(pro.Closes)
			if !ok1 || !ok2 || !ok3 || !ok4 {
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

func clockMinutes(value string) (int, bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, err1 := strconv.Atoi(parts[0])
	minute, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}
