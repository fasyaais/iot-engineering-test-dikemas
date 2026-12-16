package commands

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

func (r *Repository) Insert(ctx context.Context, id, machineID, commandName, valueJSON, payloadJSON string,
	issuedAt, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO commands (id, machine_id, command, value, payload, status, issued_at, expires_at)
		VALUES ($1, $2, $3, $4::jsonb, $5::jsonb, 'pending', $6, $7)`,
		id, machineID, commandName, valueJSON, payloadJSON, issuedAt, expiresAt)
	if err != nil {
		return fmt.Errorf("insert command: %w", err)
	}
	return nil
}

func (r *Repository) MarkFailed(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE commands SET status = 'failed', reason = 'publish_failed'
		WHERE id = $1 AND status = 'pending'`, id)
	if err != nil {
		return fmt.Errorf("mark command failed: %w", err)
	}
	return nil
}

func (r *Repository) MarkSent(ctx context.Context, id string, sentAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE commands SET status = 'sent', sent_at = $2
		WHERE id = $1 AND status = 'pending'`, id, sentAt)
	if err != nil {
		return fmt.Errorf("mark command sent: %w", err)
	}
	return nil
}

func (r *Repository) Get(ctx context.Context, commandID string) (Command, error) {
	return scanCommand(r.pool.QueryRow(ctx, `
		SELECT id, machine_id, command, value, status, reason, issued_at, expires_at,
		       sent_at, acked_at, reported_state
		FROM commands WHERE id = $1`, commandID))
}

func (r *Repository) ListByMachine(ctx context.Context, machineID string, limit int) ([]Command, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, machine_id, command, value, status, reason, issued_at, expires_at,
		       sent_at, acked_at, reported_state
		FROM commands
		WHERE machine_id = $1
		ORDER BY created_at DESC
		LIMIT $2`, machineID, limit)
	if err != nil {
		return nil, fmt.Errorf("list commands: %w", err)
	}
	defer rows.Close()

	result := make([]Command, 0, limit)
	for rows.Next() {
		command, err := scanCommand(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, command)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate commands: %w", err)
	}
	return result, nil
}

func (r *Repository) UpdateAck(ctx context.Context, commandID, machineID, status, reason, state string,
	receivedAt time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE commands SET
			status = $3,
			reason = $4,
			reported_state = NULLIF($5, ''),
			acked_at = $6
		WHERE id = $1::uuid AND machine_id = $2 AND status IN ('pending', 'sent')`,
		commandID, machineID, status, reason, state, receivedAt)
	if err != nil {
		return false, fmt.Errorf("update command ack: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func scanCommand(row pgx.Row) (Command, error) {
	var command Command
	var value []byte
	err := row.Scan(
		&command.ID, &command.MachineID, &command.Command, &value, &command.Status,
		&command.Reason, &command.IssuedAt, &command.ExpiresAt, &command.SentAt,
		&command.AckedAt, &command.State,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Command{}, ErrNotFound
	}
	if err != nil {
		return Command{}, fmt.Errorf("scan command: %w", err)
	}
	if len(value) > 0 {
		command.Value = json.RawMessage(value)
	} else {
		command.Value = json.RawMessage(`null`)
	}
	return command, nil
}
