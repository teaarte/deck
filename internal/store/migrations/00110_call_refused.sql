-- +goose Up
-- 1 when the model refused the call for a limit: it used nothing, and only a model's card of limits reads it.
ALTER TABLE llm_call ADD COLUMN refused INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE llm_call DROP COLUMN refused;
