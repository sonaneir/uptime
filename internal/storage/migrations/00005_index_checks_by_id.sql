-- +goose Up
-- Pages of checks are read by ID.
CREATE INDEX checks_monitor_id_idx ON checks (monitor_id, id DESC);

-- +goose Down
DROP INDEX checks_monitor_id_idx;
