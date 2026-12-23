package pgscheduling

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"seve/internal/platform"
	"seve/internal/postgres"
	"seve/internal/scheduling"
)

// SaveWait locks the caller's active waits, returns a duplicate, or inserts one request.
func (r *Repository) SaveWait(ctx context.Context, wait scheduling.Wait, duration int, candidates []platform.ProfessionalID) (scheduling.Wait, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, wait.ClientID().String()); err != nil {
		return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
	}
	locked, err := tx.Query(ctx, `SELECT id FROM waits WHERE client_account_id = $1 AND status = 'active' FOR UPDATE`, postgres.UUID(wait.ClientID()))
	if err != nil {
		return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
	}
	locked.Close()
	existing, found, err := findActiveWait(ctx, tx, wait)
	if err != nil {
		return scheduling.Wait{}, false, err
	}
	if found {
		if err := tx.Commit(ctx); err != nil {
			return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
		}
		return existing, false, nil
	}
	var active int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM waits WHERE client_account_id = $1 AND status = 'active'`, postgres.UUID(wait.ClientID())).Scan(&active); err != nil {
		return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
	}
	if active >= 10 {
		return scheduling.Wait{}, false, scheduling.ErrWaitLimit
	}
	end := wait.Starts().Add(time.Duration(duration) * time.Minute)
	taken, err := occupiedByOther(ctx, tx, wait.ClientID(), candidates, wait.Starts(), end)
	if err != nil {
		return scheduling.Wait{}, false, err
	}
	if !taken {
		return scheduling.Wait{}, false, scheduling.ErrTimeOpen
	}
	prof := platform.ProfessionalID{}
	if id := wait.ProfessionalID(); id != nil {
		prof = *id
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO waits (
			id, client_account_id, business_id, location_id, professional_id,
			starts_at, service_key, status, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,'active',$8)`,
		postgres.UUID(wait.ID()), postgres.UUID(wait.ClientID()), postgres.UUID(wait.BusinessID()),
		postgres.UUID(wait.LocationID()), postgres.UUID(prof), wait.Starts(), wait.ServiceKey(), wait.CreatedAt()); err != nil {
		return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
	}
	for i, serviceID := range wait.ServiceIDs() {
		if _, err := tx.Exec(ctx, `INSERT INTO wait_services (wait_id, position, service_id) VALUES ($1,$2,$3)`,
			postgres.UUID(wait.ID()), i+1, postgres.UUID(serviceID)); err != nil {
			return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
	}
	return wait, true, nil
}

func occupiedByOther(ctx context.Context, tx pgx.Tx, client platform.AccountID, candidates []platform.ProfessionalID, start, end time.Time) (bool, error) {
	if len(candidates) == 0 {
		return false, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT professional_id FROM appointments
		WHERE status = 'booked' AND client_account_id <> $1 AND professional_id = ANY($2)
		  AND starts_at < $3 AND ends_at > $4`,
		postgres.UUID(client), postgres.UUIDs(candidates), end, start)
	if err != nil {
		return false, fmt.Errorf("save wait: %w", err)
	}
	defer rows.Close()
	seen := map[platform.ProfessionalID]bool{}
	for rows.Next() {
		var id pgtype.UUID
		if err := rows.Scan(&id); err != nil {
			return false, fmt.Errorf("save wait: %w", err)
		}
		seen[postgres.ID[platform.ProfessionalID](id)] = true
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("save wait: %w", err)
	}
	for _, id := range candidates {
		if !seen[id] {
			return false, nil
		}
	}
	return true, nil
}

func findActiveWait(ctx context.Context, tx pgx.Tx, wait scheduling.Wait) (scheduling.Wait, bool, error) {
	prof := platform.ProfessionalID{}
	if id := wait.ProfessionalID(); id != nil {
		prof = *id
	}
	rows, err := tx.Query(ctx, `
		SELECT w.id, w.client_account_id, w.business_id, w.location_id, w.professional_id,
		       w.starts_at, w.status, w.opening_mail_id, w.created_at,
		       COALESCE(ac.email, ''), COALESCE(ac.closed_at IS NOT NULL, false)
		FROM waits w
		LEFT JOIN accounts ac ON ac.id = w.client_account_id
		WHERE w.client_account_id = $1 AND w.location_id = $2 AND w.starts_at = $3
		  AND w.service_key = $4 AND w.professional_id IS NOT DISTINCT FROM $5 AND w.status = 'active'`,
		postgres.UUID(wait.ClientID()), postgres.UUID(wait.LocationID()), wait.Starts(), wait.ServiceKey(), postgres.UUID(prof))
	if err != nil {
		return scheduling.Wait{}, false, fmt.Errorf("save wait: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return scheduling.Wait{}, false, rows.Err()
	}
	loaded, err := scanWait(rows)
	rows.Close()
	if err != nil {
		return scheduling.Wait{}, false, err
	}
	foundRows := []scheduling.Wait{loaded}
	if err := attachWaitServices(ctx, tx, foundRows); err != nil {
		return scheduling.Wait{}, false, err
	}
	return foundRows[0], true, nil
}

// ListActiveWaits returns the client's active waits in start order.
func (r *Repository) ListActiveWaits(ctx context.Context, client platform.AccountID) ([]scheduling.Wait, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT w.id, w.client_account_id, w.business_id, w.location_id, w.professional_id,
		       w.starts_at, w.status, w.opening_mail_id, w.created_at,
		       COALESCE(ac.email, ''), COALESCE(ac.closed_at IS NOT NULL, false)
		FROM waits w
		LEFT JOIN accounts ac ON ac.id = w.client_account_id
		WHERE w.client_account_id = $1 AND w.status = 'active'
		ORDER BY w.starts_at, w.id`, postgres.UUID(client))
	if err != nil {
		return nil, fmt.Errorf("list waits: %w", err)
	}
	defer rows.Close()
	var out []scheduling.Wait
	for rows.Next() {
		wait, err := scanWait(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, wait)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list waits: %w", err)
	}
	rows.Close()
	if err := attachWaitServices(ctx, r.pool, out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []scheduling.Wait{}
	}
	return out, nil
}

// ExpireWaits marks the given active waits expired in one update.
func (r *Repository) ExpireWaits(ctx context.Context, ids []platform.WaitID) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := r.pool.Exec(ctx, `UPDATE waits SET status = 'expired' WHERE status = 'active' AND id = ANY($1)`, postgres.UUIDs(ids)); err != nil {
		return fmt.Errorf("expire waits: %w", err)
	}
	return nil
}

// LeaveWait sets left on the caller's active row.
func (r *Repository) LeaveWait(ctx context.Context, client platform.AccountID, id platform.WaitID) error {
	tag, err := r.pool.Exec(ctx, `UPDATE waits SET status = 'left' WHERE id = $1 AND client_account_id = $2 AND status = 'active'`, postgres.UUID(id), postgres.UUID(client))
	if err != nil {
		return fmt.Errorf("leave wait: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return scheduling.ErrNotFound
	}
	return nil
}

// EndWaits closes the account's active waits and inserts no mail.
func (r *Repository) EndWaits(ctx context.Context, client platform.AccountID) error {
	if _, err := r.pool.Exec(ctx, `UPDATE waits SET status = 'closed' WHERE client_account_id = $1 AND status = 'active'`, postgres.UUID(client)); err != nil {
		return fmt.Errorf("end waits: %w", err)
	}
	return nil
}

func scanWait(row pgx.Row) (scheduling.Wait, error) {
	var id, clientID, businessID, locationID, professionalID, openingID pgtype.UUID
	var starts, created time.Time
	var status, email string
	var closed bool
	if err := row.Scan(&id, &clientID, &businessID, &locationID, &professionalID, &starts, &status, &openingID, &created, &email, &closed); err != nil {
		return scheduling.Wait{}, fmt.Errorf("scan wait: %w", err)
	}
	var professional *platform.ProfessionalID
	if professionalID.Valid {
		parsed := postgres.ID[platform.ProfessionalID](professionalID)
		professional = &parsed
	}
	var opening *platform.MailID
	if openingID.Valid {
		parsed := postgres.ID[platform.MailID](openingID)
		opening = &parsed
	}
	return scheduling.LoadWait(
		postgres.ID[platform.WaitID](id), postgres.ID[platform.AccountID](clientID),
		postgres.ID[platform.BusinessID](businessID), postgres.ID[platform.LocationID](locationID),
		professional, nil, starts, status, opening, created, email, closed,
	), nil
}

func attachWaitServices(ctx context.Context, q queryer, waits []scheduling.Wait) error {
	if len(waits) == 0 {
		return nil
	}
	ids := make([]platform.WaitID, len(waits))
	for i, wait := range waits {
		ids[i] = wait.ID()
	}
	rows, err := q.Query(ctx, `SELECT wait_id, service_id FROM wait_services WHERE wait_id = ANY($1) ORDER BY wait_id, position`, postgres.UUIDs(ids))
	if err != nil {
		return fmt.Errorf("list wait services: %w", err)
	}
	defer rows.Close()
	grouped := map[platform.WaitID][]platform.ServiceID{}
	for rows.Next() {
		var waitID, serviceID pgtype.UUID
		if err := rows.Scan(&waitID, &serviceID); err != nil {
			return fmt.Errorf("scan wait service: %w", err)
		}
		id := postgres.ID[platform.WaitID](waitID)
		grouped[id] = append(grouped[id], postgres.ID[platform.ServiceID](serviceID))
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list wait services: %w", err)
	}
	for i, wait := range waits {
		opening, has := wait.OpeningMailID()
		var openingID *platform.MailID
		if has {
			openingID = &opening
		}
		waits[i] = scheduling.LoadWait(
			wait.ID(), wait.ClientID(), wait.BusinessID(), wait.LocationID(), wait.ProfessionalID(),
			grouped[wait.ID()], wait.Starts(), wait.Status(), openingID, wait.CreatedAt(), wait.Email(), wait.AccountClosed(),
		)
	}
	return nil
}

func loadSnapshot(ctx context.Context, tx pgx.Tx, business platform.BusinessID, lockWaits bool) (scheduling.Snapshot, error) {
	visits, err := loadVisits(ctx, tx, business)
	if err != nil {
		return scheduling.Snapshot{}, err
	}
	blocks, err := loadBlocks(ctx, tx, business)
	if err != nil {
		return scheduling.Snapshot{}, err
	}
	waits, err := loadActiveWaits(ctx, tx, business, lockWaits)
	if err != nil {
		return scheduling.Snapshot{}, err
	}
	return scheduling.Snapshot{Visits: visits, Blocks: blocks, Waits: waits}, nil
}

func loadVisits(ctx context.Context, tx pgx.Tx, business platform.BusinessID) ([]scheduling.Record, error) {
	rows, err := tx.Query(ctx, appointmentSelect+` WHERE a.business_id = $1 ORDER BY a.starts_at`, postgres.UUID(business))
	if err != nil {
		return nil, fmt.Errorf("list appointments: %w", err)
	}
	defer rows.Close()
	out := []scheduling.Record{}
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list appointments: %w", err)
	}
	if err := attachLines(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func loadBlocks(ctx context.Context, tx pgx.Tx, business platform.BusinessID) ([]scheduling.TimeBlock, error) {
	rows, err := tx.Query(ctx, `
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
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list blocks: %w", err)
	}
	return out, nil
}

func loadActiveWaits(ctx context.Context, tx pgx.Tx, business platform.BusinessID, lock bool) ([]scheduling.Wait, error) {
	query := `
		SELECT w.id, w.client_account_id, w.business_id, w.location_id, w.professional_id,
		       w.starts_at, w.status, w.opening_mail_id, w.created_at,
		       COALESCE(ac.email, ''), COALESCE(ac.closed_at IS NOT NULL, false)
		FROM waits w
		LEFT JOIN accounts ac ON ac.id = w.client_account_id
		WHERE w.business_id = $1 AND w.status = 'active'
		ORDER BY w.starts_at, w.id`
	if lock {
		query += ` FOR UPDATE OF w`
	}
	rows, err := tx.Query(ctx, query, postgres.UUID(business))
	if err != nil {
		return nil, fmt.Errorf("list waits: %w", err)
	}
	defer rows.Close()
	var out []scheduling.Wait
	for rows.Next() {
		wait, err := scanWait(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, wait)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list waits: %w", err)
	}
	rows.Close()
	if err := attachWaitServices(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

func applyDecide(ctx context.Context, tx pgx.Tx, business platform.BusinessID, before scheduling.Snapshot, decide scheduling.Decider) error {
	if decide == nil {
		return nil
	}
	visits, err := loadVisits(ctx, tx, business)
	if err != nil {
		return err
	}
	blocks, err := loadBlocks(ctx, tx, business)
	if err != nil {
		return err
	}
	effect, err := decide(ctx, before, scheduling.Snapshot{Visits: visits, Blocks: blocks, Waits: before.Waits})
	if err != nil {
		return err
	}
	return applyEffect(ctx, tx, effect)
}

func applyEffect(ctx context.Context, tx pgx.Tx, effect scheduling.Effect) error {
	ended := map[platform.WaitID]bool{}
	for _, end := range effect.Ends {
		tag, err := tx.Exec(ctx, `UPDATE waits SET status = $2 WHERE id = $1 AND status = 'active'`, postgres.UUID(end.WaitID), end.Status)
		if err != nil {
			return fmt.Errorf("update wait: %w", err)
		}
		if tag.RowsAffected() == 1 {
			ended[end.WaitID] = true
		}
	}
	for _, id := range effect.Clear {
		if ended[id] {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE waits SET opening_mail_id = NULL WHERE id = $1 AND status = 'active'`, postgres.UUID(id)); err != nil {
			return fmt.Errorf("clear wait: %w", err)
		}
	}
	for _, opening := range effect.Openings {
		if ended[opening.WaitID] {
			continue
		}
		var status string
		var mailID pgtype.UUID
		err := tx.QueryRow(ctx, `SELECT status, opening_mail_id FROM waits WHERE id = $1`, postgres.UUID(opening.WaitID)).Scan(&status, &mailID)
		if err != nil {
			return fmt.Errorf("read wait: %w", err)
		}
		if status != "active" || mailID.Valid {
			continue
		}
		if err := postgres.InsertMail(ctx, tx, opening.Mail.ID, opening.Mail.To, opening.Mail.Subject, opening.Mail.Body, opening.Mail.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE waits SET opening_mail_id = $2 WHERE id = $1 AND status = 'active' AND opening_mail_id IS NULL`, postgres.UUID(opening.WaitID), postgres.UUID(opening.Mail.ID)); err != nil {
			return fmt.Errorf("queue opening: %w", err)
		}
	}
	return nil
}
