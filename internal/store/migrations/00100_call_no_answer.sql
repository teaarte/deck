-- +goose Up
-- The journal keeps no answer: a call settled after the owner's yes hands its answer to the caller in memory.
ALTER TABLE tool_call DROP COLUMN result;

-- +goose Down
ALTER TABLE tool_call ADD COLUMN result TEXT NOT NULL DEFAULT '';
