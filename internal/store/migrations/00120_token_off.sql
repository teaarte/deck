-- +goose Up
-- The owner turned the automation token off: its calls are refused until it is turned on.
ALTER TABLE automation_token ADD COLUMN off INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE automation_token DROP COLUMN off;
