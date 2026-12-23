package identity

import (
	"context"
	"testing"
	"time"

	"seve/internal/platform"
)

func TestCloseAccount(t *testing.T) {
	ctx := context.Background()
	repo := NewMemRepository()
	ender := &recordEnder{}
	svc := NewService(repo, platform.SystemClock{}, &seqGen{}, repo, time.Hour, time.Hour, ender)
	account, token, err := svc.Register(ctx, "Blair", "blair@example.com", "100", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SignIn(ctx, "blair@example.com", "correct horse"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(ctx, token); err != nil {
		t.Fatal(err)
	}
	if ender.calls != 1 || ender.id != account.ID() {
		t.Fatalf("end waits calls %d id %s", ender.calls, ender.id)
	}
	if _, err := svc.Current(ctx, token); err != ErrUnauthenticated {
		t.Fatalf("current after close %v", err)
	}
	if _, _, err := svc.SignIn(ctx, "blair@example.com", "correct horse"); err != ErrInvalidCredentials {
		t.Fatalf("sign in after close %v", err)
	}
	closed, err := repo.FindAccountByID(ctx, account.ID())
	if err != nil {
		t.Fatal(err)
	}
	if !closed.Closed() || closed.Name() != "" || closed.Phone() != "" || closed.Email() == "blair@example.com" {
		t.Fatalf("closed account %#v email %s", closed.Closed(), closed.Email())
	}
	again, _, err := svc.Register(ctx, "Blair Two", "blair@example.com", "", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID() == account.ID() {
		t.Fatal("re-registration reused the closed account")
	}
}
