-- +goose Up
-- An answer of always to a network name says whether the name led into the local network when the owner gave it.
ALTER TABLE right_grant ADD COLUMN local INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE right_grant DROP COLUMN local;
