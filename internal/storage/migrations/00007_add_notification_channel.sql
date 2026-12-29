-- +goose Up
-- Telegram was the only channel before.
ALTER TABLE notifications ADD COLUMN channel TEXT NOT NULL DEFAULT 'telegram';

ALTER TABLE notifications
    ALTER COLUMN channel DROP DEFAULT,
    DROP CONSTRAINT notifications_incident_id_event_key,
    ADD CONSTRAINT notifications_incident_id_event_channel_key UNIQUE (incident_id, event, channel);

-- +goose Down
DELETE FROM notifications WHERE channel <> 'telegram';

ALTER TABLE notifications
    DROP CONSTRAINT notifications_incident_id_event_channel_key,
    ADD CONSTRAINT notifications_incident_id_event_key UNIQUE (incident_id, event);

ALTER TABLE notifications DROP COLUMN channel;
