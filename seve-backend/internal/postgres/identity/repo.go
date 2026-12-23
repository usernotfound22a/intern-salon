package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/identity"
	"seve/internal/platform"
	"seve/internal/postgres"
)

// Repository stores accounts, sessions, and reset tokens.
type Repository struct {
	pool *pgxpool.Pool
}

// New returns an identity repository.
func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ identity.Repository = (*Repository)(nil)
var _ identity.Mailer = (*Repository)(nil)

// CreateAccount inserts the account and its first session in one transaction.
func (r *Repository) CreateAccount(ctx context.Context, account identity.Account, session identity.Session) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("create account: %w", err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO accounts (id, name, email, phone, password_hash) VALUES ($1, $2, $3, $4, $5)`,
		postgres.UUID(account.ID()), account.Name(), account.Email(), account.Phone(), account.PasswordHash())
	if err != nil {
		if postgres.SQLState(err) == "23505" {
			return identity.ErrEmailTaken
		}
		return fmt.Errorf("create account: %w", err)
	}
	if err := insertSession(ctx, tx, session); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("create account: %w", err)
	}
	return nil
}

// FindAccountByEmail loads an account by its stored email.
func (r *Repository) FindAccountByEmail(ctx context.Context, email string) (identity.Account, error) {
	return scanAccount(r.pool.QueryRow(ctx, accountSelect+` WHERE email = $1`, email))
}

// FindAccountByID loads an account by id.
func (r *Repository) FindAccountByID(ctx context.Context, id platform.AccountID) (identity.Account, error) {
	return scanAccount(r.pool.QueryRow(ctx, accountSelect+` WHERE id = $1`, postgres.UUID(id)))
}

// UpdateAccount saves name, phone, and password hash.
func (r *Repository) UpdateAccount(ctx context.Context, account identity.Account) error {
	tag, err := r.pool.Exec(ctx, `UPDATE accounts SET name = $2, phone = $3, password_hash = $4 WHERE id = $1`,
		postgres.UUID(account.ID()), account.Name(), account.Phone(), account.PasswordHash())
	if err != nil {
		return fmt.Errorf("update account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return identity.ErrNotFound
	}
	return nil
}

// CreateSession inserts one bearer session.
func (r *Repository) CreateSession(ctx context.Context, session identity.Session) error {
	return insertSession(ctx, r.pool, session)
}

// FindSession loads a session and its account.
func (r *Repository) FindSession(ctx context.Context, tokenHash string) (identity.Session, identity.Account, error) {
	var sessionID, accountID pgtype.UUID
	var hash, name, email, phone, password string
	var expires, created time.Time
	var closedAt *time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT s.id, s.account_id, s.token_hash, s.expires_at, s.created_at,
		       a.name, a.email, a.phone, a.password_hash, a.closed_at
		FROM sessions s
		JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = $1`, tokenHash).Scan(&sessionID, &accountID, &hash, &expires, &created, &name, &email, &phone, &password, &closedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Session{}, identity.Account{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Session{}, identity.Account{}, fmt.Errorf("find session: %w", err)
	}
	account := loadAccount(postgres.ID[platform.AccountID](accountID), name, email, phone, password, closedAt)
	session := identity.Session{
		ID: postgres.ID[[16]byte](sessionID), AccountID: account.ID(), TokenHash: hash, ExpiresAt: expires, CreatedAt: created,
	}
	return session, account, nil
}

// DeleteSession removes one bearer session.
func (r *Repository) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// SaveReset stores the token and its mail row in one transaction.
func (r *Repository) SaveReset(ctx context.Context, reset identity.Reset, mail identity.Mail) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save reset: %w", err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO password_resets (token_hash, account_id, expires_at) VALUES ($1, $2, $3)`,
		reset.TokenHash, postgres.UUID(reset.AccountID), reset.ExpiresAt)
	if err != nil {
		return fmt.Errorf("save reset: %w", err)
	}
	if err := postgres.InsertMail(ctx, tx, mail.ID, mail.To, mail.Subject, mail.Body, mail.CreatedAt); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("save reset: %w", err)
	}
	return nil
}

// FindReset loads a reset token.
func (r *Repository) FindReset(ctx context.Context, tokenHash string) (identity.Reset, error) {
	var accountID pgtype.UUID
	var expires time.Time
	var usedAt *time.Time
	err := r.pool.QueryRow(ctx, `SELECT account_id, expires_at, used_at FROM password_resets WHERE token_hash = $1`, tokenHash).Scan(&accountID, &expires, &usedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Reset{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Reset{}, fmt.Errorf("find reset: %w", err)
	}
	reset := identity.Reset{TokenHash: tokenHash, AccountID: postgres.ID[platform.AccountID](accountID), ExpiresAt: expires}
	if usedAt != nil {
		reset.Used = true
		reset.UsedAt = *usedAt
	}
	return reset, nil
}

// ConfirmReset saves the new password, marks the token used, and deletes sessions.
func (r *Repository) ConfirmReset(ctx context.Context, tokenHash string, account identity.Account, usedAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("confirm reset: %w", err)
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = $2 WHERE id = $1`, postgres.UUID(account.ID()), account.PasswordHash())
	if err != nil {
		return fmt.Errorf("confirm reset: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return identity.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE password_resets SET used_at = $2 WHERE token_hash = $1`, tokenHash, usedAt); err != nil {
		return fmt.Errorf("confirm reset: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE account_id = $1`, postgres.UUID(account.ID())); err != nil {
		return fmt.Errorf("confirm reset: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirm reset: %w", err)
	}
	return nil
}

// CloseAccount tombstones the account and deletes its sessions.
func (r *Repository) CloseAccount(ctx context.Context, account identity.Account) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("close account: %w", err)
	}
	defer tx.Rollback(ctx)
	var closed any
	if account.Closed() {
		closed = account.ClosedAt()
	}
	tag, err := tx.Exec(ctx, `UPDATE accounts SET name = $2, email = $3, phone = $4, closed_at = $5 WHERE id = $1`,
		postgres.UUID(account.ID()), account.Name(), account.Email(), account.Phone(), closed)
	if err != nil {
		return fmt.Errorf("close account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return identity.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE account_id = $1`, postgres.UUID(account.ID())); err != nil {
		return fmt.Errorf("close account: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("close account: %w", err)
	}
	return nil
}

const accountSelect = `SELECT id, name, email, phone, password_hash, closed_at FROM accounts`

func scanAccount(row pgx.Row) (identity.Account, error) {
	var id pgtype.UUID
	var name, email, phone, hash string
	var closedAt *time.Time
	err := row.Scan(&id, &name, &email, &phone, &hash, &closedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.Account{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Account{}, fmt.Errorf("scan account: %w", err)
	}
	return loadAccount(postgres.ID[platform.AccountID](id), name, email, phone, hash, closedAt), nil
}

func loadAccount(id platform.AccountID, name, email, phone, hash string, closedAt *time.Time) identity.Account {
	var at time.Time
	closed := false
	if closedAt != nil {
		at = *closedAt
		closed = true
	}
	return identity.LoadAccount(id, name, email, phone, hash, at, closed)
}

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func insertSession(ctx context.Context, db execer, session identity.Session) error {
	_, err := db.Exec(ctx, `INSERT INTO sessions (id, account_id, token_hash, expires_at, created_at) VALUES ($1, $2, $3, $4, $5)`,
		postgres.UUID(session.ID), postgres.UUID(session.AccountID), session.TokenHash, session.ExpiresAt, session.CreatedAt)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}
