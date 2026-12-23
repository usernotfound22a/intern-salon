package scheduling

import (
	"context"
	"strings"

	"seve/internal/platform"
)

// ListClients returns people who have booked this business.
func (s *Service) ListClients(ctx context.Context, actor Actor, q string, limit, offset int) ([]Client, error) {
	business, err := s.owned(ctx, actor)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 || offset < 0 {
		return nil, ErrInvalid
	}
	rows, err := s.repo.ListByBusiness(ctx, business.ID)
	if err != nil {
		return nil, err
	}
	byID := map[platform.AccountID]Client{}
	var order []platform.AccountID
	for _, rec := range rows {
		id := rec.Appointment.ClientID()
		if _, ok := byID[id]; ok {
			continue
		}
		client := Client{AccountID: id, Name: rec.ClientName, Email: rec.ClientEmail, Phone: rec.ClientPhone, Closed: rec.ClientClosed}
		if rec.ClientClosed {
			client.Name, client.Email, client.Phone = "", "", ""
		}
		if q != "" && !clientMatches(client, q) {
			continue
		}
		byID[id] = client
		order = append(order, id)
	}
	if offset >= len(order) {
		return []Client{}, nil
	}
	end := offset + limit
	if end > len(order) {
		end = len(order)
	}
	out := make([]Client, 0, end-offset)
	for _, id := range order[offset:end] {
		out = append(out, byID[id])
	}
	return out, nil
}

// GetClient returns one client's visits at this business.
func (s *Service) GetClient(ctx context.Context, actor Actor, accountID platform.AccountID) (Client, []Record, error) {
	business, err := s.owned(ctx, actor)
	if err != nil {
		return Client{}, nil, err
	}
	rows, err := s.repo.ListByBusiness(ctx, business.ID)
	if err != nil {
		return Client{}, nil, err
	}
	var matched []Record
	for _, rec := range rows {
		if rec.Appointment.ClientID() == accountID {
			matched = append(matched, rec)
		}
	}
	if len(matched) == 0 {
		return Client{}, nil, ErrNotFound
	}
	first := matched[0]
	client := Client{AccountID: accountID, Name: first.ClientName, Email: first.ClientEmail, Phone: first.ClientPhone, Closed: first.ClientClosed}
	if first.ClientClosed {
		client.Name, client.Email, client.Phone = "", "", ""
	}
	return client, matched, nil
}

func (s *Service) owned(ctx context.Context, actor Actor) (BusinessView, error) {
	business, err := s.reader.BusinessByOwner(ctx, actor.AccountID)
	if err != nil {
		return BusinessView{}, ErrNotFound
	}
	return business, nil
}

func clientMatches(client Client, q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return strings.Contains(strings.ToLower(client.Name), q) || strings.Contains(strings.ToLower(client.Email), q)
}
