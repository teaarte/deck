-- +goose Up
-- When an ask the owner set aside comes back; NULL while it is not set aside.
ALTER TABLE ask ADD COLUMN later_until TEXT;

-- +goose Down
ALTER TABLE ask DROP COLUMN later_until;
