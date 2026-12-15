-- +goose Up
-- A run of a trigger the owner or the master started by Run now, beside its schedule.
ALTER TABLE process ADD COLUMN run_now INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE process DROP COLUMN run_now;
