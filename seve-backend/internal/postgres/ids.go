package postgres

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// UUID encodes a 16-byte identifier. The zero value is SQL NULL.
func UUID[T ~[16]byte](id T) pgtype.UUID {
	raw := [16]byte(id)
	if raw == ([16]byte{}) {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: raw, Valid: true}
}

// ID decodes a UUID into a typed identifier.
func ID[T ~[16]byte](value pgtype.UUID) T {
	if !value.Valid {
		return T{}
	}
	return T(value.Bytes)
}

// UUIDs encodes a slice of identifiers for ANY($1).
func UUIDs[T ~[16]byte](ids []T) []pgtype.UUID {
	out := make([]pgtype.UUID, len(ids))
	for i, id := range ids {
		out[i] = UUID(id)
	}
	return out
}

// SQLState returns the PostgreSQL error code, or an empty string.
func SQLState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
