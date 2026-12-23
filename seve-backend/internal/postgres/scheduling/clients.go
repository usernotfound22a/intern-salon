package pgscheduling

import (
	"context"

	"seve/internal/platform"
	"seve/internal/postgres"
	"seve/internal/scheduling"
)

// ListByClient returns every visit for one client. Contact fields come from the account row,
// so a closed account contributes the visit with empty name, email, and phone.
func (r *Repository) ListByClient(ctx context.Context, client platform.AccountID) ([]scheduling.Record, error) {
	return r.list(ctx, `a.client_account_id = $1`, postgres.UUID(client))
}

// ListByBusiness returns every visit for one business. The schedule keeps a visit when its
// start falls on the requested civil date in that visit's location time zone.
func (r *Repository) ListByBusiness(ctx context.Context, business platform.BusinessID) ([]scheduling.Record, error) {
	if business.IsZero() {
		return r.list(ctx, `true`)
	}
	return r.list(ctx, `a.business_id = $1`, postgres.UUID(business))
}
