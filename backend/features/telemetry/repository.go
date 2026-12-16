package telemetry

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

func (r *Repository) Insert(ctx context.Context, machineID string, payload Payload, deviceTS *time.Time,
	receivedAt time.Time, raw []byte) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO telemetry (
			machine_id, sequence, device_ts, received_at, device_status, vibration,
			current, motor_status, relay_status, valve_percent, alarm_status, outputs_ok, payload
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb)
		ON CONFLICT (machine_id, sequence) DO NOTHING`,
		machineID, payload.Sequence, deviceTS, receivedAt, payload.DeviceStatus,
		payload.Vibration, payload.Current, payload.MotorStatus, payload.RelayStatus,
		payload.ValvePercent, payload.AlarmStatus, payload.OutputsOK, string(raw))
	if err != nil {
		return false, fmt.Errorf("insert telemetry: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repository) History(ctx context.Context, machineID string, limit int, from, to *time.Time) ([]Sample, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT sequence, COALESCE(device_ts, received_at), received_at, device_status,
		       vibration, current, motor_status, relay_status,
		       valve_percent, alarm_status, outputs_ok
		FROM telemetry
		WHERE machine_id = $1
		  AND ($3::timestamptz IS NULL OR received_at >= $3)
		  AND ($4::timestamptz IS NULL OR received_at <= $4)
		ORDER BY received_at DESC
		LIMIT $2`,
		machineID, limit, from, to)
	if err != nil {
		return nil, fmt.Errorf("query telemetry: %w", err)
	}
	defer rows.Close()

	samples := make([]Sample, 0, limit)
	for rows.Next() {
		var sample Sample
		if err := rows.Scan(
			&sample.Sequence, &sample.Timestamp, &sample.ReceivedAt, &sample.DeviceStatus,
			&sample.Vibration, &sample.Current, &sample.MotorStatus, &sample.RelayStatus,
			&sample.ValvePercent, &sample.AlarmStatus, &sample.OutputsOK,
		); err != nil {
			return nil, fmt.Errorf("scan telemetry: %w", err)
		}
		samples = append(samples, sample)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry: %w", err)
	}
	for i, j := 0, len(samples)-1; i < j; i, j = i+1, j-1 {
		samples[i], samples[j] = samples[j], samples[i]
	}
	return samples, nil
}
