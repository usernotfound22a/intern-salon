//go:build postgres

package catalog_test

import (
	"context"
	"os"
	"testing"

	"seve/internal/catalog"
	"seve/internal/platform"
	"seve/internal/postgres"
	pgcatalog "seve/internal/postgres/catalog"
)

func TestOwnerIsUnique(t *testing.T) {
	url := os.Getenv("SEVE_DATABASE_URL")
	if url == "" {
		t.Skip("SEVE_DATABASE_URL is unset")
	}
	ctx := context.Background()
	pool, err := postgres.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	repo := pgcatalog.New(pool)
	owner, _ := platform.NewAccountID(platform.RandomGenerator{})
	first, firstLocation := business(t, owner)
	if err := repo.CreateBusiness(ctx, first, firstLocation); err != nil {
		t.Fatal(err)
	}
	second, secondLocation := business(t, owner)
	if err := repo.CreateBusiness(ctx, second, secondLocation); err != catalog.ErrBusinessExists {
		t.Fatalf("second business %v", err)
	}
}

func business(t *testing.T, owner platform.AccountID) (catalog.Business, catalog.Location) {
	t.Helper()
	gen := platform.RandomGenerator{}
	businessID, err := platform.NewBusinessID(gen)
	if err != nil {
		t.Fatal(err)
	}
	locationID, err := platform.NewLocationID(gen)
	if err != nil {
		t.Fatal(err)
	}
	row, err := catalog.NewBusiness(businessID, owner, "North", "", "ada@example.com", "USD")
	if err != nil {
		t.Fatal(err)
	}
	location, err := catalog.NewLocation(locationID, businessID, "Main", "1 Lake", "Kathmandu", "Asia/Kathmandu", "111", []catalog.Hour{{Weekday: "monday", Opens: "09:00", Closes: "17:00"}})
	if err != nil {
		t.Fatal(err)
	}
	return row, location
}
