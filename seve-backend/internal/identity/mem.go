package identity

import (
	"context"
	"sync"
	"time"

	"seve/internal/platform"
)

// MemRepository is a handwritten in-memory store for tests.
type MemRepository struct {
	mu       sync.Mutex
	accounts map[platform.AccountID]Account
	byEmail  map[string]platform.AccountID
	sessions map[string]Session
	resets   map[string]Reset
	Mail     []Mail
}

var _ Repository = (*MemRepository)(nil)
var _ Mailer = (*MemRepository)(nil)

// NewMemRepository returns an empty store.
func NewMemRepository() *MemRepository {
	return &MemRepository{
		accounts: map[platform.AccountID]Account{},
		byEmail:  map[string]platform.AccountID{},
		sessions: map[string]Session{},
		resets:   map[string]Reset{},
	}
}

func (m *MemRepository) CreateAccount(_ context.Context, account Account, session Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byEmail[account.Email()]; ok {
		return ErrEmailTaken
	}
	m.accounts[account.ID()] = account
	m.byEmail[account.Email()] = account.ID()
	m.sessions[session.TokenHash] = session
	return nil
}

func (m *MemRepository) FindAccountByEmail(_ context.Context, email string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byEmail[email]
	if !ok {
		return Account{}, ErrNotFound
	}
	return m.accounts[id], nil
}

func (m *MemRepository) FindAccountByID(_ context.Context, id platform.AccountID) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	account, ok := m.accounts[id]
	if !ok {
		return Account{}, ErrNotFound
	}
	return account, nil
}

func (m *MemRepository) UpdateAccount(_ context.Context, account Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.accounts[account.ID()]
	if !ok {
		return ErrNotFound
	}
	if current.Email() != account.Email() {
		delete(m.byEmail, current.Email())
		if _, taken := m.byEmail[account.Email()]; taken {
			return ErrEmailTaken
		}
		m.byEmail[account.Email()] = account.ID()
	}
	m.accounts[account.ID()] = account
	return nil
}

func (m *MemRepository) CreateSession(_ context.Context, session Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[session.TokenHash] = session
	return nil
}

func (m *MemRepository) FindSession(_ context.Context, tokenHash string) (Session, Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[tokenHash]
	if !ok {
		return Session{}, Account{}, ErrNotFound
	}
	account, ok := m.accounts[session.AccountID]
	if !ok {
		return Session{}, Account{}, ErrNotFound
	}
	return session, account, nil
}

func (m *MemRepository) DeleteSession(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, tokenHash)
	return nil
}

func (m *MemRepository) SaveReset(_ context.Context, reset Reset, mail Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resets[reset.TokenHash] = reset
	m.Mail = append(m.Mail, mail)
	return nil
}

func (m *MemRepository) FindReset(_ context.Context, tokenHash string) (Reset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	reset, ok := m.resets[tokenHash]
	if !ok {
		return Reset{}, ErrNotFound
	}
	return reset, nil
}

func (m *MemRepository) ConfirmReset(_ context.Context, tokenHash string, account Account, usedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	reset, ok := m.resets[tokenHash]
	if !ok || reset.Used {
		return ErrResetInvalid
	}
	reset.Used = true
	reset.UsedAt = usedAt
	m.resets[tokenHash] = reset
	m.accounts[account.ID()] = account
	for hash, session := range m.sessions {
		if session.AccountID == account.ID() {
			delete(m.sessions, hash)
		}
	}
	return nil
}

func (m *MemRepository) CloseAccount(_ context.Context, account Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.accounts[account.ID()]
	if !ok {
		return ErrNotFound
	}
	delete(m.byEmail, current.Email())
	if _, taken := m.byEmail[account.Email()]; taken {
		return ErrEmailTaken
	}
	m.byEmail[account.Email()] = account.ID()
	m.accounts[account.ID()] = account
	for hash, session := range m.sessions {
		if session.AccountID == account.ID() {
			delete(m.sessions, hash)
		}
	}
	return nil
}
