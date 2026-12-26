-- +goose Up
CREATE TABLE checks (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id BIGINT NOT NULL REFERENCES monitors (id),
    checked_at TIMESTAMPTZ NOT NULL,
    duration INTERVAL NOT NULL,
    success BOOLEAN NOT NULL,
    reason TEXT NOT NULL
);

CREATE INDEX checks_monitor_time_idx ON checks (monitor_id, checked_at DESC);

CREATE TABLE incidents (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id BIGINT NOT NULL REFERENCES monitors (id),
    reason TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ CHECK (resolved_at >= started_at)
);

-- Covers open incidents only, so a monitor can have many resolved ones.
CREATE UNIQUE INDEX incidents_one_open_idx ON incidents (monitor_id) WHERE resolved_at IS NULL;

CREATE TABLE notifications (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    incident_id BIGINT NOT NULL REFERENCES incidents (id),
    event TEXT NOT NULL CHECK (event IN ('opened', 'resolved')),
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL,
    sent_at TIMESTAMPTZ,
    UNIQUE (incident_id, event)
);

CREATE INDEX notifications_pending_idx ON notifications (next_attempt_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE notifications;
DROP TABLE incidents;
DROP TABLE checks;
