package pgscheduling

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"seve/internal/platform"
	"seve/internal/postgres"
	"seve/internal/scheduling"
)

// CreateBlock inserts one block. Existing appointments stay as they are.
func (r *Repository) CreateBlock(ctx context.Context, block scheduling.TimeBlock) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO time_blocks (id, business_id, kind, professional_id, location_id, starts_at, ends_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		postgres.UUID(block.ID()), postgres.UUID(block.BusinessID()), block.Kind(),
		postgres.UUID(block.ProfessionalID()), postgres.UUID(block.LocationID()), block.Starts(), block.Ends())
	if err != nil {
		return fmt.Errorf("create block: %w", err)
	}
	return nil
}

// ListBlocks returns every block for a business. The service applies the caller's window.
func (r *Repository) ListBlocks(ctx context.Context, business platform.BusinessID) ([]scheduling.TimeBlock, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, business_id, kind, professional_id, location_id, starts_at, ends_at
		FROM time_blocks WHERE business_id = $1 ORDER BY starts_at`, postgres.UUID(business))
	if err != nil {
		return nil, fmt.Errorf("list blocks: %w", err)
	}
	defer rows.Close()
	out := []scheduling.TimeBlock{}
	for rows.Next() {
		block, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, block)
	}
	return out, rows.Err()
}

// DeleteBlock removes one block.
func (r *Repository) DeleteBlock(ctx context.Context, id platform.TimeBlockID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM time_blocks WHERE id = $1`, postgres.UUID(id))
	if err != nil {
		return fmt.Errorf("delete block: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return scheduling.ErrNotFound
	}
	return nil
}

// GetBlock loads one block.
func (r *Repository) GetBlock(ctx context.Context, id platform.TimeBlockID) (scheduling.TimeBlock, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, business_id, kind, professional_id, location_id, starts_at, ends_at
		FROM time_blocks WHERE id = $1`, postgres.UUID(id))
	if err != nil {
		return scheduling.TimeBlock{}, fmt.Errorf("get block: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return scheduling.TimeBlock{}, err
		}
		return scheduling.TimeBlock{}, scheduling.ErrNotFound
	}
	return scanBlock(rows)
}

func scanBlock(row pgx.Row) (scheduling.TimeBlock, error) {
	var id, businessID, professionalID, locationID pgtype.UUID
	var kind string
	var starts, ends time.Time
	err := row.Scan(&id, &businessID, &kind, &professionalID, &locationID, &starts, &ends)
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduling.TimeBlock{}, scheduling.ErrNotFound
	}
	if err != nil {
		return scheduling.TimeBlock{}, fmt.Errorf("scan block: %w", err)
	}
	return scheduling.LoadTimeBlock(
		postgres.ID[platform.TimeBlockID](id), postgres.ID[platform.BusinessID](businessID), kind,
		postgres.ID[platform.ProfessionalID](professionalID), postgres.ID[platform.LocationID](locationID), starts, ends), nil
}
