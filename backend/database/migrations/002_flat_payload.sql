ALTER TABLE telemetry RENAME COLUMN seq TO sequence;
ALTER TABLE telemetry RENAME COLUMN state TO device_status;
ALTER TABLE telemetry RENAME COLUMN temperature_c TO temperature;
ALTER TABLE telemetry RENAME COLUMN vibration_g TO vibration;
ALTER TABLE telemetry RENAME COLUMN current_a TO current;
ALTER TABLE telemetry ADD COLUMN humidity DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE telemetry ADD COLUMN motor_status BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE telemetry ADD COLUMN relay_status BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE telemetry DROP COLUMN warning;
ALTER TABLE telemetry DROP COLUMN net;
ALTER TABLE telemetry DROP COLUMN buffered;
ALTER TABLE telemetry DROP COLUMN dropped;

ALTER TABLE commands RENAME COLUMN type TO command;
ALTER TABLE commands RENAME COLUMN params TO value;
ALTER TABLE commands ALTER COLUMN value SET DEFAULT 'null'::jsonb;
