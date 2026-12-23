package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"seve/internal/platform"
)

// Session is one bearer login.
type Session struct {
	ID        [16]byte
	AccountID platform.AccountID
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// Reset is a single-use password reset token.
type Reset struct {
	TokenHash string
	AccountID platform.AccountID
	ExpiresAt time.Time
	UsedAt    time.Time
	Used      bool
}

// Mail is one outbound message.
type Mail struct {
	ID        platform.MailID
	To        string
	Subject   string
	Body      string
	CreatedAt time.Time
}

// Repository stores accounts and sessions.
type Repository interface {
	CreateAccount(ctx context.Context, account Account, session Session) error
	FindAccountByEmail(ctx context.Context, email string) (Account, error)
	FindAccountByID(ctx context.Context, id platform.AccountID) (Account, error)
	UpdateAccount(ctx context.Context, account Account) error
	CreateSession(ctx context.Context, session Session) error
	FindSession(ctx context.Context, tokenHash string) (Session, Account, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	SaveReset(ctx context.Context, reset Reset, mail Mail) error
	FindReset(ctx context.Context, tokenHash string) (Reset, error)
	ConfirmReset(ctx context.Context, tokenHash string, account Account, usedAt time.Time) error
	CloseAccount(ctx context.Context, account Account) error
}

// Mailer enqueues a password-reset message in the same transaction as the token.
type Mailer interface {
	SaveReset(ctx context.Context, reset Reset, mail Mail) error
}

// WaitEnder closes the active waits of an account after the account itself is closed.
type WaitEnder interface {
	EndWaits(ctx context.Context, accountID platform.AccountID) error
}

// Service owns account use cases.
type Service struct {
	repo       Repository
	mail       Mailer
	clock      platform.Clock
	ids        platform.Generator
	sessionTTL time.Duration
	resetTTL   time.Duration
	waits      WaitEnder
}

// NewService wires the account use cases. waits is called after the account is closed.
func NewService(repo Repository, clock platform.Clock, ids platform.Generator, mail Mailer, sessionTTL, resetTTL time.Duration, waits WaitEnder) *Service {
	return &Service{repo: repo, mail: mail, clock: clock, ids: ids, sessionTTL: sessionTTL, resetTTL: resetTTL, waits: waits}
}

// Register creates an account and a session.
func (s *Service) Register(ctx context.Context, name, email, phone, password string) (Account, string, error) {
	if err := validatePassword(password); err != nil {
		return Account{}, "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return Account{}, "", fmt.Errorf("hash password: %w", err)
	}
	id, err := platform.NewAccountID(s.ids)
	if err != nil {
		return Account{}, "", err
	}
	account, err := NewAccount(id, name, email, phone, string(hash))
	if err != nil {
		return Account{}, "", err
	}
	if _, err := s.repo.FindAccountByEmail(ctx, account.Email()); err == nil {
		return Account{}, "", ErrEmailTaken
	} else if !errors.Is(err, ErrNotFound) {
		return Account{}, "", err
	}
	raw, session, err := s.newSession(account.ID())
	if err != nil {
		return Account{}, "", err
	}
	if err := s.repo.CreateAccount(ctx, account, session); err != nil {
		return Account{}, "", err
	}
	return account, raw, nil
}

// SignIn checks the password and opens a session.
func (s *Service) SignIn(ctx context.Context, email, password string) (Account, string, error) {
	account, err := s.repo.FindAccountByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, ErrNotFound) || (err == nil && account.Closed()) {
		return Account{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return Account{}, "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(account.PasswordHash()), []byte(password)) != nil {
		return Account{}, "", ErrInvalidCredentials
	}
	raw, session, err := s.newSession(account.ID())
	if err != nil {
		return Account{}, "", err
	}
	if err := s.repo.CreateSession(ctx, session); err != nil {
		return Account{}, "", err
	}
	return account, raw, nil
}

// SignOut deletes the current session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	if _, err := s.Current(ctx, token); err != nil {
		return err
	}
	if err := s.repo.DeleteSession(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("sign out: %w", err)
	}
	return nil
}

// Current returns the account for a bearer token.
func (s *Service) Current(ctx context.Context, token string) (Account, error) {
	if token == "" {
		return Account{}, ErrUnauthenticated
	}
	session, account, err := s.repo.FindSession(ctx, hashToken(token))
	if errors.Is(err, ErrNotFound) {
		return Account{}, ErrUnauthenticated
	}
	if err != nil {
		return Account{}, err
	}
	if account.Closed() || !session.ExpiresAt.After(s.clock.Now()) {
		return Account{}, ErrUnauthenticated
	}
	return account, nil
}

// Update changes the signed-in account's name, phone, or password.
func (s *Service) Update(ctx context.Context, token string, name *string, phone *string, clearPhone bool, password *string) (Account, error) {
	account, err := s.Current(ctx, token)
	if err != nil {
		return Account{}, err
	}
	nextName := account.Name()
	if name != nil {
		nextName = *name
	}
	nextPhone := account.Phone()
	if clearPhone {
		nextPhone = ""
	} else if phone != nil {
		nextPhone = *phone
	}
	account, err = account.WithProfile(nextName, nextPhone)
	if err != nil {
		return Account{}, err
	}
	if password != nil {
		if err := validatePassword(*password); err != nil {
			return Account{}, err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*password), 12)
		if err != nil {
			return Account{}, fmt.Errorf("hash password: %w", err)
		}
		account = account.WithPassword(string(hash))
	}
	if err := s.repo.UpdateAccount(ctx, account); err != nil {
		return Account{}, err
	}
	return account, nil
}

// RequestReset emails a token when the account is open. Unknown emails get the same result.
func (s *Service) RequestReset(ctx context.Context, email string) error {
	account, err := s.repo.FindAccountByEmail(ctx, normalizeEmail(email))
	if err != nil || account.Closed() {
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		return nil
	}
	raw, err := randomToken()
	if err != nil {
		return err
	}
	mailID, err := platform.NewMailID(s.ids)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	reset := Reset{
		TokenHash: hashToken(raw),
		AccountID: account.ID(),
		ExpiresAt: now.Add(s.resetTTL),
	}
	mail := Mail{
		ID:        mailID,
		To:        account.Email(),
		Subject:   "Reset your password",
		Body:      "Use this token to choose a new password: " + raw,
		CreatedAt: now,
	}
	if err := s.mail.SaveReset(ctx, reset, mail); err != nil {
		return fmt.Errorf("save reset: %w", err)
	}
	return nil
}

// ConfirmReset sets a new password and deletes older sessions.
func (s *Service) ConfirmReset(ctx context.Context, token, password string) error {
	if err := validatePassword(password); err != nil {
		return ErrResetInvalid
	}
	reset, err := s.repo.FindReset(ctx, hashToken(token))
	if err != nil || reset.Used || !reset.ExpiresAt.After(s.clock.Now()) {
		return ErrResetInvalid
	}
	account, err := s.repo.FindAccountByID(ctx, reset.AccountID)
	if err != nil || account.Closed() {
		return ErrResetInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	account = account.WithPassword(string(hash))
	if err := s.repo.ConfirmReset(ctx, reset.TokenHash, account, s.clock.Now()); err != nil {
		return err
	}
	return nil
}

// Close tombstones the account and deletes its sessions.
func (s *Service) Close(ctx context.Context, token string) error {
	account, err := s.Current(ctx, token)
	if err != nil {
		return err
	}
	tombstone := "closed+" + account.ID().String() + "@closed.invalid"
	closed := account.Close(s.clock.Now(), tombstone)
	if err := s.repo.CloseAccount(ctx, closed); err != nil {
		return fmt.Errorf("close account: %w", err)
	}
	if err := s.waits.EndWaits(ctx, account.ID()); err != nil {
		return fmt.Errorf("close account: %w", err)
	}
	return nil
}

func (s *Service) newSession(accountID platform.AccountID) (string, Session, error) {
	raw, err := randomToken()
	if err != nil {
		return "", Session{}, err
	}
	id, err := s.ids.New()
	if err != nil {
		return "", Session{}, fmt.Errorf("session id: %w", err)
	}
	now := s.clock.Now()
	return raw, Session{
		ID:        id,
		AccountID: accountID,
		TokenHash: hashToken(raw),
		ExpiresAt: now.Add(s.sessionTTL),
		CreatedAt: now,
	}, nil
}

func validatePassword(password string) error {
	n := len([]byte(password))
	if n < 8 || n > 72 {
		return fmt.Errorf("password must be 8 to 72 bytes: %w", ErrInvalid)
	}
	return nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
