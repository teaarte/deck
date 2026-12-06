-- +goose Up
-- A failure handed to the master: once an hour a key (project, event, command), the master's run and what came of it.
CREATE TABLE master_handover (
    workspace_id INTEGER NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    project_id INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    command TEXT NOT NULL,
    kind TEXT NOT NULL,
    type TEXT NOT NULL DEFAULT '',
    about INTEGER REFERENCES process(id) ON DELETE SET NULL,
    process_id INTEGER REFERENCES process(id) ON DELETE SET NULL,
    state TEXT NOT NULL,
    at TEXT NOT NULL,
    PRIMARY KEY (workspace_id, key)
);
CREATE INDEX master_handover_process ON master_handover (process_id);

-- The incidents the marks kept stay in the history of the episodes, the newest of a key.
INSERT OR REPLACE INTO master_handover (workspace_id, key, project_id, command, kind, type, about, state, at)
WITH i AS (SELECT workspace_id, project_id, value, substr(name, 20) AS rest FROM mark
    WHERE name GLOB 'processes:incident:*' AND project_id IS NOT NULL)
SELECT i.workspace_id, i.project_id || '.incident.' || p.command, i.project_id, p.command, 'incident',
    substr(i.rest, instr(i.rest, '.') + 1), p.id, 'started', i.value
FROM i JOIN process p ON p.id = CAST(substr(i.rest, 1, instr(i.rest, '.') - 1) AS INTEGER)
ORDER BY i.value;

DELETE FROM mark WHERE name GLOB 'processes:master_error:*' OR name GLOB 'processes:screen_error:*'
    OR name GLOB 'processes:incident:*';

-- +goose Down
DROP TABLE master_handover;
