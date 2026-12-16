package machines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Ensure(ctx context.Context, site, machineID string) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO machines (id, site, name, online)
		VALUES ($1, $2, $1, FALSE)
		ON CONFLICT (id) DO NOTHING`, machineID, site)
	if err != nil {
		return fmt.Errorf("ensure machine: %w", err)
	}
	return nil
}

func (r *Repository) Touch(ctx context.Context, site, machineID string, at time.Time, snapshot []byte) error {
	var snapshotValue any
	if len(snapshot) > 0 {
		snapshotValue = string(snapshot)
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO machines (id, site, name, online, last_seen_at, last_snapshot, updated_at)
		VALUES ($1, $2, $1, TRUE, $3, $4::jsonb, NOW())
		ON CONFLICT (id) DO UPDATE SET
			online = TRUE,
			last_seen_at = $3,
			last_snapshot = COALESCE($4::jsonb, machines.last_snapshot),
			updated_at = NOW()`,
		machineID, site, at, snapshotValue)
	if err != nil {
		return fmt.Errorf("touch machine: %w", err)
	}
	return nil
}

func (r *Repository) SetAvailability(ctx context.Context, site, machineID string, online bool, at time.Time) (Machine, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Machine{}, false, fmt.Errorf("begin availability transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var wasOnline bool
	var exists bool
	err = tx.QueryRow(ctx, `SELECT online FROM machines WHERE id = $1 FOR UPDATE`, machineID).Scan(&wasOnline)
	if errors.Is(err, pgx.ErrNoRows) {
		exists = false
		wasOnline = false
	} else if err != nil {
		return Machine{}, false, fmt.Errorf("read machine availability: %w", err)
	} else {
		exists = true
	}

	if !exists {
		_, err = tx.Exec(ctx, `
			INSERT INTO machines (id, site, name, online, last_seen_at)
			VALUES ($1, $2, $1, $3, $4)`,
			machineID, site, online, nullableTime(online, at))
		if err != nil {
			return Machine{}, false, fmt.Errorf("insert machine availability: %w", err)
		}
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE machines SET
				online = $2,
				last_seen_at = CASE WHEN $2 THEN $3 ELSE last_seen_at END,
				updated_at = NOW()
			WHERE id = $1`,
			machineID, online, at)
		if err != nil {
			return Machine{}, false, fmt.Errorf("update machine availability: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Machine{}, false, fmt.Errorf("commit availability: %w", err)
	}

	machine, err := r.Get(ctx, machineID)
	if err != nil {
		return Machine{}, false, err
	}
	return machine, wasOnline != online || !exists, nil
}

func (r *Repository) MarkStaleOffline(ctx context.Context, cutoff time.Time) ([]Machine, error) {
	rows, err := r.pool.Query(ctx, `
		UPDATE machines SET online = FALSE, updated_at = NOW()
		WHERE online = TRUE AND (last_seen_at IS NULL OR last_seen_at < $1)
		RETURNING id, site, name, online, last_seen_at, last_snapshot`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("mark stale machines offline: %w", err)
	}
	defer rows.Close()

	machines, err := scanMachines(rows)
	if err != nil {
		return nil, err
	}
	return machines, nil
}

func (r *Repository) List(ctx context.Context) ([]Machine, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, site, name, online, last_seen_at, last_snapshot
		FROM machines ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list machines: %w", err)
	}
	defer rows.Close()

	machines, err := scanMachines(rows)
	if err != nil {
		return nil, err
	}
	if machines == nil {
		machines = []Machine{}
	}
	return machines, nil
}

func (r *Repository) Get(ctx context.Context, machineID string) (Machine, error) {
	var machine Machine
	var snapshot []byte
	var lastSeen *time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT id, site, name, online, last_seen_at, last_snapshot
		FROM machines WHERE id = $1`, machineID).
		Scan(&machine.ID, &machine.Site, &machine.Name, &machine.Online, &lastSeen, &snapshot)
	if errors.Is(err, pgx.ErrNoRows) {
		return Machine{}, ErrNotFound
	}
	if err != nil {
		return Machine{}, fmt.Errorf("get machine: %w", err)
	}
	machine.LastSeenAt = lastSeen
	if len(snapshot) > 0 {
		machine.LastSnapshot = json.RawMessage(snapshot)
	}
	return machine, nil
}

func nullableTime(enabled bool, at time.Time) *time.Time {
	if !enabled {
		return nil
	}
	return &at
}

func scanMachines(rows pgx.Rows) ([]Machine, error) {
	var result []Machine
	for rows.Next() {
		var machine Machine
		var snapshot []byte
		var lastSeen *time.Time
		if err := rows.Scan(&machine.ID, &machine.Site, &machine.Name, &machine.Online, &lastSeen, &snapshot); err != nil {
			return nil, fmt.Errorf("scan machine: %w", err)
		}
		machine.LastSeenAt = lastSeen
		if len(snapshot) > 0 {
			machine.LastSnapshot = json.RawMessage(snapshot)
		}
		result = append(result, machine)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate machines: %w", err)
	}
	return result, nil
}
