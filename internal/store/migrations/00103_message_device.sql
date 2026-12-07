-- +goose Up
-- The owner's device a message was sent from, 0 for none: the master shows a screen on the device of the last one.
ALTER TABLE chat_message ADD COLUMN device INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE chat_message DROP COLUMN device;
