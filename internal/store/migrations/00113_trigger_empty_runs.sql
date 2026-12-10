-- +goose Up
-- The runs in a row the trigger started that ended empty, and the last process counted, so a run counts once.
ALTER TABLE "trigger" ADD COLUMN empty_runs INTEGER NOT NULL DEFAULT 0;
ALTER TABLE "trigger" ADD COLUMN empty_last INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE "trigger" DROP COLUMN empty_last;
ALTER TABLE "trigger" DROP COLUMN empty_runs;
