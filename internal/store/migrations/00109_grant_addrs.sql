-- +goose Up
-- The addresses of the local network the owner saw a granted name lead to, comma-separated; a local grant of before,
-- which kept none, asks again at its next start.
ALTER TABLE right_grant ADD COLUMN addrs TEXT NOT NULL DEFAULT '';
ALTER TABLE right_grant DROP COLUMN local;

-- +goose Down
ALTER TABLE right_grant ADD COLUMN local INTEGER NOT NULL DEFAULT 0;
UPDATE right_grant SET local = 1 WHERE addrs != '';
ALTER TABLE right_grant DROP COLUMN addrs;
