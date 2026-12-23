package notification

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"seve/internal/notification"
	"seve/internal/platform"
	"seve/internal/postgres"
)

// Store reads and marks outbound mail.
type Store struct {
	pool *pgxpool.Pool
}

// New returns the mail store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

var _ notification.Store = (*Store)(nil)

// Pending returns mail that has not been sent.
func (s *Store) Pending(ctx context.Context, limit int) ([]notification.Message, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `SELECT id, to_address, subject, body FROM outbound_mail WHERE sent_at IS NULL ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("pending mail: %w", err)
	}
	defer rows.Close()
	out := []notification.Message{}
	for rows.Next() {
		var id pgtype.UUID
		var msg notification.Message
		if err := rows.Scan(&id, &msg.To, &msg.Subject, &msg.Body); err != nil {
			return nil, fmt.Errorf("pending mail: %w", err)
		}
		msg.ID = platform.MailID(id.Bytes).String()
		out = append(out, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pending mail: %w", err)
	}
	return out, nil
}

// MarkSent records a successful delivery.
func (s *Store) MarkSent(ctx context.Context, id string, at time.Time) error {
	parsed, err := parseID(id)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE outbound_mail SET sent_at = $2 WHERE id = $1 AND sent_at IS NULL`, postgres.UUID(parsed), at)
	if err != nil {
		return fmt.Errorf("mark sent: %w", err)
	}
	return nil
}

func parseID(value string) ([16]byte, error) {
	clean := strings.ReplaceAll(strings.TrimSpace(value), "-", "")
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != 16 {
		return [16]byte{}, fmt.Errorf("mail id: %v", err)
	}
	var id [16]byte
	copy(id[:], raw)
	return id, nil
}
