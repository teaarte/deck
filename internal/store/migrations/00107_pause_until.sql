-- +goose Up
-- When the owner's pause of a project or a trigger ends; '' while it holds until the owner resumes.
ALTER TABLE project ADD COLUMN paused_until TEXT NOT NULL DEFAULT '';
ALTER TABLE "trigger" ADD COLUMN paused_until TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE "trigger" DROP COLUMN paused_until;
ALTER TABLE project DROP COLUMN paused_until;
