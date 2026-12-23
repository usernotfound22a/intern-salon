//go:build postgres

package identity_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/identity"
	"seve/internal/platform"
	"seve/internal/postgres"
	pgidentity "seve/internal/postgres/identity"
)

func TestResetMailSameTransaction(t *testing.T) {
	repo, pool := openIdentity(t)
	ctx := context.Background()
	account := mustAccount(t)
	sessionID, _ := platform.RandomGenerator{}.New()
	session := identity.Session{ID: sessionID, AccountID: account.ID(), TokenHash: "hash-one", ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now()}
	if err := repo.CreateAccount(ctx, account, session); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateAccount(ctx, account, session); err != identity.ErrEmailTaken {
		t.Fatalf("duplicate %v", err)
	}
	mailID, _ := platform.NewMailID(platform.RandomGenerator{})
	if _, err := pool.Exec(ctx, `INSERT INTO outbound_mail (id, to_address, subject, body, created_at) VALUES ($1, 'a@b.c', 's', 'b', now())`, postgres.UUID(mailID)); err != nil {
		t.Fatal(err)
	}
	reset := identity.Reset{TokenHash: "reset-one", AccountID: account.ID(), ExpiresAt: time.Now().Add(time.Hour)}
	err := repo.SaveReset(ctx, reset, identity.Mail{ID: mailID, To: account.Email(), Subject: "Reset", Body: "token", CreatedAt: time.Now()})
	if err == nil {
		t.Fatal("conflicting mail was saved")
	}
	if _, err := repo.FindReset(ctx, reset.TokenHash); err != identity.ErrNotFound {
		t.Fatalf("reset remained %v", err)
	}
}

func openIdentity(t *testing.T) (*pgidentity.Repository, *pgxpool.Pool) {
	t.Helper()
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
	return pgidentity.New(pool), pool
}

func mustAccount(t *testing.T) identity.Account {
	t.Helper()
	id, err := platform.NewAccountID(platform.RandomGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	account, err := identity.NewAccount(id, "Ada", id.String()+"@example.com", "", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return account
}
