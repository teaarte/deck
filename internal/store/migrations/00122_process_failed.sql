-- +goose Up
-- A run that failed: an error, cut by a restart, or done off its schema; the one home of the fact.
ALTER TABLE process ADD COLUMN failed INTEGER GENERATED ALWAYS AS (state IN ('error', 'interrupted') OR state = 'done' AND not_by_schema = 1) VIRTUAL NOT NULL;

-- +goose Down
ALTER TABLE process DROP COLUMN failed;
