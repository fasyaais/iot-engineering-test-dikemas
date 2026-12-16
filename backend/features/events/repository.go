package events

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Insert(ctx context.Context, machineID, eventID string, ts *time.Time, receivedAt time.Time,
	eventType, cause, severity string, value float64, payload []byte) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO events (machine_id, event_id, ts, received_at, type, cause, severity, value, payload)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb)
		ON CONFLICT (machine_id, event_id) DO NOTHING`,
		machineID, eventID, ts, receivedAt, eventType, cause, severity, value, string(payload))
	if err != nil {
		return false, fmt.Errorf("insert event: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) List(ctx context.Context, machineID string, limit int) ([]Event, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT event_id, COALESCE(ts, received_at), received_at, type, cause, severity, value
		FROM events
		WHERE machine_id = $1
		ORDER BY received_at DESC
		LIMIT $2`, machineID, limit)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()

	result := make([]Event, 0, limit)
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.EventID, &event.TS, &event.Received, &event.Type, &event.Cause,
			&event.Severity, &event.Value); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		result = append(result, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	return result, nil
}
