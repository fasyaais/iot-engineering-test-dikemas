CREATE TABLE IF NOT EXISTS machines (
    id TEXT PRIMARY KEY,
    site TEXT NOT NULL,
    name TEXT NOT NULL,
    online BOOLEAN NOT NULL DEFAULT FALSE,
    last_seen_at TIMESTAMPTZ,
    last_snapshot JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS telemetry (
    id BIGSERIAL PRIMARY KEY,
    machine_id TEXT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    seq BIGINT NOT NULL,
    device_ts TIMESTAMPTZ,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    state TEXT NOT NULL,
    temperature_c DOUBLE PRECISION NOT NULL DEFAULT 0,
    vibration_g DOUBLE PRECISION NOT NULL DEFAULT 0,
    current_a DOUBLE PRECISION NOT NULL DEFAULT 0,
    warning BOOLEAN NOT NULL DEFAULT FALSE,
    net TEXT NOT NULL DEFAULT '',
    buffered INTEGER NOT NULL DEFAULT 0,
    dropped INTEGER NOT NULL DEFAULT 0,
    payload JSONB NOT NULL,
    UNIQUE (machine_id, seq)
);

CREATE INDEX IF NOT EXISTS idx_telemetry_machine_time
    ON telemetry (machine_id, received_at DESC);

CREATE TABLE IF NOT EXISTS events (
    id BIGSERIAL PRIMARY KEY,
    machine_id TEXT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    event_id TEXT NOT NULL,
    ts TIMESTAMPTZ,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    type TEXT NOT NULL,
    cause TEXT NOT NULL DEFAULT '',
    severity TEXT NOT NULL DEFAULT 'info',
    value DOUBLE PRECISION NOT NULL DEFAULT 0,
    payload JSONB NOT NULL,
    UNIQUE (machine_id, event_id)
);

CREATE INDEX IF NOT EXISTS idx_events_machine_time
    ON events (machine_id, received_at DESC);

CREATE TABLE IF NOT EXISTS commands (
    id UUID PRIMARY KEY,
    machine_id TEXT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    params JSONB NOT NULL DEFAULT '{}'::jsonb,
    payload JSONB NOT NULL,
    status TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    issued_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    sent_at TIMESTAMPTZ,
    acked_at TIMESTAMPTZ,
    reported_state TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_commands_machine_created
    ON commands (machine_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_commands_status_expiry
    ON commands (status, expires_at);
