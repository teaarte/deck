-- +goose Up
-- How often the owner's devices read a module's screens and tabs and the owner called its commands, a row a day;
-- deck keeps 13 weeks of it.
CREATE TABLE module_use (
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('screen', 'tab', 'command')),
    screen TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL DEFAULT '',
    day TEXT NOT NULL,
    count INTEGER NOT NULL,
    PRIMARY KEY (project_id, kind, screen, name, day)
) WITHOUT ROWID;
CREATE INDEX module_use_day ON module_use (day);

-- +goose Down
DROP TABLE module_use;
