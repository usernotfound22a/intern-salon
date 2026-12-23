package identity

import (
	"context"
	"strings"
	"testing"
	"time"

	"seve/internal/platform"
)

type seqGen struct{ n byte }

func (g *seqGen) New() ([16]byte, error) {
	g.n++
	var b [16]byte
	b[15] = g.n
	b[6] = 0x40
	b[8] = 0x80
	return b, nil
}

type noopEnder struct{}

func (noopEnder) EndWaits(context.Context, platform.AccountID) error { return nil }

type recordEnder struct {
	id    platform.AccountID
	calls int
}

func (e *recordEnder) EndWaits(_ context.Context, id platform.AccountID) error {
	e.calls++
	e.id = id
	return nil
}

func newTestService(t *testing.T, at time.Time) (*Service, *MemRepository, *platform.FixedClock) {
	t.Helper()
	repo := NewMemRepository()
	clock := &platform.FixedClock{At: at}
	svc := NewService(repo, clock, &seqGen{}, repo, time.Hour, time.Hour, noopEnder{})
	return svc, repo, clock
}

func TestAccountUseCases(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	svc, repo, clock := newTestService(t, start)

	t.Run("password length", func(t *testing.T) {
		if _, _, err := svc.Register(ctx, "A", "short@example.com", "", "1234567"); err == nil {
			t.Fatal("expected short password to fail")
		}
		long := strings.Repeat("a", 73)
		if _, _, err := svc.Register(ctx, "A", "long@example.com", "", long); err == nil {
			t.Fatal("expected long password to fail")
		}
		if _, _, err := svc.Register(ctx, "A", "eight@example.com", "", "12345678"); err != nil {
			t.Fatal(err)
		}
		exact := strings.Repeat("b", 72)
		if _, _, err := svc.Register(ctx, "B", "seventy@example.com", "", exact); err != nil {
			t.Fatal(err)
		}
	})

	account, token, err := svc.Register(ctx, "Ada Owner", "Ada@Example.com", "555", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if account.Email() != "ada@example.com" {
		t.Fatalf("email %s", account.Email())
	}
	if _, _, err := svc.Register(ctx, "Other", "ada@example.com", "", "correct horse"); err != ErrEmailTaken {
		t.Fatalf("duplicate err %v", err)
	}

	if _, err := svc.Current(ctx, token); err != nil {
		t.Fatal(err)
	}
	signed, token2, err := svc.SignIn(ctx, "ADA@example.com", "correct horse")
	if err != nil || signed.ID() != account.ID() {
		t.Fatal(err)
	}
	if _, _, err := svc.SignIn(ctx, "ada@example.com", "wrong password"); err != ErrInvalidCredentials {
		t.Fatalf("bad password %v", err)
	}
	if err := svc.SignOut(ctx, token2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Current(ctx, token2); err != ErrUnauthenticated {
		t.Fatalf("signed out %v", err)
	}

	next := "new password"
	updated, err := svc.Update(ctx, token, nil, nil, false, &next)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SignIn(ctx, updated.Email(), "correct horse"); err != ErrInvalidCredentials {
		t.Fatal("old password still works")
	}
	if _, _, err := svc.SignIn(ctx, updated.Email(), next); err != nil {
		t.Fatal(err)
	}

	before := len(repo.Mail)
	if err := svc.RequestReset(ctx, "missing@example.com"); err != nil {
		t.Fatal(err)
	}
	if len(repo.Mail) != before {
		t.Fatal("unknown email queued mail")
	}
	if err := svc.RequestReset(ctx, "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	if len(repo.Mail) != before+1 {
		t.Fatal("reset mail missing")
	}
	raw := strings.TrimPrefix(repo.Mail[len(repo.Mail)-1].Body, "Use this token to choose a new password: ")
	if err := svc.ConfirmReset(ctx, raw, "reset password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SignIn(ctx, "ada@example.com", "reset password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SignIn(ctx, "ada@example.com", next); err != ErrInvalidCredentials {
		t.Fatal("previous password still works")
	}
	if err := svc.ConfirmReset(ctx, raw, "another password"); err != ErrResetInvalid {
		t.Fatalf("second confirm %v", err)
	}

	if err := svc.RequestReset(ctx, "ada@example.com"); err != nil {
		t.Fatal(err)
	}
	expired := strings.TrimPrefix(repo.Mail[len(repo.Mail)-1].Body, "Use this token to choose a new password: ")
	clock.At = clock.At.Add(2 * time.Hour)
	if err := svc.ConfirmReset(ctx, expired, "later password"); err != ErrResetInvalid {
		t.Fatalf("expired %v", err)
	}
}
