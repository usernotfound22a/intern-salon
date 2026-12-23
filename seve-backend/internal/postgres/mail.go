package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"seve/internal/platform"
)

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// InsertMail writes one outbound message. Callers include it in their own transaction.
func InsertMail(ctx context.Context, db execer, id platform.MailID, to, subject, body string, created time.Time) error {
	if created.IsZero() {
		created = time.Now().UTC()
	}
	_, err := db.Exec(ctx, `INSERT INTO outbound_mail (id, to_address, subject, body, created_at) VALUES ($1, $2, $3, $4, $5)`,
		UUID(id), to, subject, body, created)
	if err != nil {
		return fmt.Errorf("insert mail: %w", err)
	}
	return nil
}
