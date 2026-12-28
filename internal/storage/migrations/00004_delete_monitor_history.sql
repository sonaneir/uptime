-- +goose Up
ALTER TABLE checks
    DROP CONSTRAINT checks_monitor_id_fkey,
    ADD CONSTRAINT checks_monitor_id_fkey FOREIGN KEY (monitor_id) REFERENCES monitors (id) ON DELETE CASCADE;

ALTER TABLE incidents
    DROP CONSTRAINT incidents_monitor_id_fkey,
    ADD CONSTRAINT incidents_monitor_id_fkey FOREIGN KEY (monitor_id) REFERENCES monitors (id) ON DELETE CASCADE;

ALTER TABLE notifications
    DROP CONSTRAINT notifications_incident_id_fkey,
    ADD CONSTRAINT notifications_incident_id_fkey FOREIGN KEY (incident_id) REFERENCES incidents (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE notifications
    DROP CONSTRAINT notifications_incident_id_fkey,
    ADD CONSTRAINT notifications_incident_id_fkey FOREIGN KEY (incident_id) REFERENCES incidents (id);

ALTER TABLE incidents
    DROP CONSTRAINT incidents_monitor_id_fkey,
    ADD CONSTRAINT incidents_monitor_id_fkey FOREIGN KEY (monitor_id) REFERENCES monitors (id);

ALTER TABLE checks
    DROP CONSTRAINT checks_monitor_id_fkey,
    ADD CONSTRAINT checks_monitor_id_fkey FOREIGN KEY (monitor_id) REFERENCES monitors (id);