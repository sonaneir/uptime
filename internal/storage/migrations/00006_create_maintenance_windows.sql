-- +goose Up
CREATE TABLE maintenance_windows (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id BIGINT REFERENCES monitors (id) ON DELETE CASCADE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL CHECK (starts_at < ends_at),
    reason TEXT NOT NULL
);

-- +goose Down
DROP TABLE maintenance_windows;