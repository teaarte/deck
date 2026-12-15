-- name: SetHealth :execrows
INSERT INTO health (workspace_id, project_id, subject, status, error, updated_at)
VALUES (sqlc.narg(workspace_id), sqlc.narg(project_id), sqlc.arg(subject), sqlc.arg(status), sqlc.arg(error), CAST(sqlc.arg(now) AS TEXT))
ON CONFLICT (coalesce(workspace_id, 0), subject) DO UPDATE SET status = excluded.status, error = excluded.error,
    updated_at = excluded.updated_at
WHERE health.status != excluded.status OR health.error != excluded.error;


-- name: SeeHealth :execrows
UPDATE health SET seen_at = CAST(sqlc.arg(now) AS TEXT)
WHERE subject = sqlc.arg(subject) AND (workspace_id IS NULL OR workspace_id = sqlc.arg(workspace_id))
  AND project_id IS sqlc.narg(project_id) AND status = 'error';


-- name: ListHealth :many
-- title is the name the owner gave the account a row names (settings.Title), read in the same query.
SELECT sqlc.embed(h), CAST(coalesce(p.name, '') AS TEXT) AS project, CAST(coalesce(t.value, '') AS TEXT) AS title
FROM health h LEFT JOIN project p ON p.id = h.project_id
LEFT JOIN setting t ON t.workspace_id = coalesce(h.workspace_id, sqlc.narg(workspace_id)) AND t.key = 'title:' || substr(h.subject, instr(h.subject, ':') + 1)
WHERE h.workspace_id IS NULL OR h.workspace_id = sqlc.narg(workspace_id)
ORDER BY h.subject;


-- name: MarkHealthy :exec
INSERT INTO health (subject, status, error, updated_at) VALUES (sqlc.arg(subject), 'ok', '', CAST(sqlc.arg(now) AS TEXT))
ON CONFLICT (coalesce(workspace_id, 0), subject) DO UPDATE SET status = 'ok', error = '', updated_at = excluded.updated_at
WHERE health.status IN ('needs_login', 'paused');


-- name: SetHealthVersion :exec
UPDATE health SET version = sqlc.arg(version) WHERE workspace_id IS NULL AND subject = sqlc.arg(subject);


-- name: SetHealthCheck :exec
UPDATE health SET verdict = sqlc.arg(verdict), speed = sqlc.arg(speed) WHERE workspace_id IS NULL AND subject = sqlc.arg(subject);


-- name: DeleteScreenHealth :exec
DELETE FROM health WHERE project_id = sqlc.arg(project_id) AND subject GLOB CAST(sqlc.arg(subjects) AS TEXT);


-- name: DeleteModelHealth :exec
DELETE FROM health WHERE health.workspace_id = sqlc.arg(workspace_id) AND health.subject = sqlc.arg(model)
    OR health.workspace_id IS NULL AND health.subject = sqlc.arg(provider)
    AND NOT EXISTS (SELECT 1 FROM model m WHERE m.name = CAST(sqlc.arg(name) AS TEXT));


-- name: GetHealthAt :one
SELECT * FROM health WHERE coalesce(workspace_id, 0) = CAST(sqlc.arg(workspace) AS INTEGER) AND subject = sqlc.arg(subject);


-- name: ClearHealth :exec
DELETE FROM health WHERE coalesce(workspace_id, 0) = CAST(sqlc.arg(workspace) AS INTEGER) AND subject = sqlc.arg(subject);


-- name: ListLastRunsFailed :many
-- The projects of a workspace whose last finished run, not a trial, failed, with that run and how many runs of its
-- command failed since one of it was done.
SELECT j.name AS project, j.id AS project_id, p.id, p.command, p.error, CAST(coalesce(p.finished_at, '') AS TEXT) AS finished_at,
    CAST((SELECT count(*) FROM process f WHERE f.project_id = j.id AND f.command = p.command AND f.trial = 0
      AND (f.state IN ('error', 'interrupted') OR (f.state = 'done' AND f.not_by_schema = 1))
      AND f.id > coalesce((SELECT max(g.id) FROM process g WHERE g.project_id = j.id AND g.command = p.command AND g.trial = 0
        AND g.state = 'done' AND g.not_by_schema = 0), 0)) AS INTEGER) AS times
FROM project j JOIN process p ON p.id = (SELECT q.id FROM process q WHERE q.project_id = j.id AND q.finished_at IS NOT NULL
    AND q.trial = 0 ORDER BY q.id DESC LIMIT 1)
WHERE j.workspace_id = sqlc.arg(workspace_id)
  AND (p.state IN ('error', 'interrupted') OR (p.state = 'done' AND p.not_by_schema = 1)) AND p.error_type != 'deck.tools'
ORDER BY j.name;
