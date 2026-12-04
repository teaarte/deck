-- +goose Up
-- The https link a module was installed from, and the version the library's index gave it; no version when the link
-- is not an entry of the library.
ALTER TABLE project ADD COLUMN link TEXT NOT NULL DEFAULT '';
ALTER TABLE project ADD COLUMN library_version TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE project DROP COLUMN library_version;
ALTER TABLE project DROP COLUMN link;
